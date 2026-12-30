package provider

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

type (
	attributes = map[string]schema.Attribute
	values     = map[string]any
)

// call is what a resource gets to work with.
type call struct {
	*bmcapi.Board
	// imported is true from an import until the first apply after it. That
	// apply records the configuration and must not start anything on the board.
	imported bool
	diags    *diag.Diagnostics
}

// model is the state of a resource. Every model embeds identity or onNode.
type model[M any] interface {
	*M
	// toID sets the id. word is the name of the resource without the prefix.
	toID(word string)
	// fromID returns the attributes that an import takes from the id.
	fromID(id, word string) (values, error)
}

// identity is for what a board has once. The id is a fixed word.
type identity struct {
	ID types.String `tfsdk:"id"`
}

func (i *identity) toID(word string) { i.ID = types.StringValue(word) }

func (i *identity) fromID(id, word string) (values, error) {
	if id != word {
		return nil, fmt.Errorf("a board has only one, and its id is %q, not %q", word, id)
	}
	return nil, nil
}

// onNode is for what each node has. The id is the number of the node.
type onNode struct {
	identity
	Node types.Int64 `tfsdk:"node"`
}

func (n *onNode) toID(string) { n.ID = types.StringValue(strconv.FormatInt(n.Node.ValueInt64(), 10)) }

func (n *onNode) fromID(id, _ string) (values, error) {
	node, err := strconv.Atoi(id)
	if err != nil || node < 1 || node > 4 {
		return nil, fmt.Errorf("the id is the number of the node, 1 to 4, not %q", id)
	}
	return values{"node": int64(node)}, nil
}

// index is the number bmcd uses for the node.
func (n *onNode) index() int { return int(n.Node.ValueInt64()) - 1 }

// number is the node attribute. A resource never moves to another node.
func number(about string) schema.Attribute {
	return schema.Int64Attribute{Required: true, Description: about + " (1-4).",
		Validators:    []validator.Int64{int64validator.Between(1, 4)},
		PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}}
}

// limited adds the timeouts block. Set definition.timeout with it.
type limited struct {
	Timeouts timeouts.Value `tfsdk:"timeouts"`
}

func (l *limited) limit(ctx context.Context, create bool, standard time.Duration) (time.Duration, diag.Diagnostics) {
	if create {
		return l.Timeouts.Create(ctx, standard)
	}
	return l.Timeouts.Update(ctx, standard)
}

// definition is a resource. The functions change the model they get; the
// result becomes the state.
type definition[M any, P model[M]] struct {
	name       string
	about      string
	attributes attributes
	checks     []resource.ConfigValidator
	timeout    time.Duration // of an apply, if the model has limited
	noImport   string        // why it cannot be imported

	// write creates or updates. state is nil when it creates.
	write func(ctx context.Context, c *call, plan, state P) error
	// read refreshes the state, and says whether the object still exists.
	// Without it the state stays as it is.
	read func(ctx context.Context, c *call, state P) (bool, error)
	// remove undoes it. Without it the board keeps what it has.
	remove func(ctx context.Context, c *call, state P) error
}

func (d definition[M, P]) resource() resource.Resource { return &managed[M, P]{definition: d} }

type managed[M any, P model[M]] struct {
	definition[M, P]
	board *bmcapi.Board
}

var (
	_ resource.ResourceWithConfigure        = &managed[hostname, *hostname]{}
	_ resource.ResourceWithConfigValidators = &managed[hostname, *hostname]{}
	_ resource.ResourceWithImportState      = &managed[hostname, *hostname]{}
)

func (r *managed[M, P]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.name
}

func (r *managed[M, P]) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: r.about, Attributes: attributes{
		"id": schema.StringAttribute{Computed: true, Description: "The id, as `terraform import` takes it.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
	}}
	maps.Copy(resp.Schema.Attributes, r.attributes)
	if r.timeout > 0 {
		about := fmt.Sprintf("How long an apply may take. The default is %s.", r.timeout)
		resp.Schema.Blocks = map[string]schema.Block{"timeouts": timeouts.Block(ctx,
			timeouts.Opts{Create: true, Update: true, CreateDescription: about, UpdateDescription: about})}
	}
}

func (r *managed[M, P]) ConfigValidators(context.Context) []resource.ConfigValidator { return r.checks }

func (r *managed[M, P]) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.board, _ = req.ProviderData.(*bmcapi.Board)
}

// failed reports an error, and a board that is not configured.
func (r *managed[M, P]) failed(diags *diag.Diagnostics, doing string, err error) bool {
	if err != nil {
		diags.AddError(fmt.Sprintf("Error %s turingpi_%s", doing, r.name), err.Error())
	}
	return diags.HasError()
}

func (r *managed[M, P]) apply(ctx context.Context, c *call, plan, state P) error {
	if c.Board == nil {
		return errNoBoard
	}
	if l, is := any(plan).(interface {
		limit(context.Context, bool, time.Duration) (time.Duration, diag.Diagnostics)
	}); is {
		limit, diags := l.limit(ctx, state == nil, r.timeout)
		c.diags.Append(diags...)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	if err := r.write(ctx, c, plan, state); err != nil {
		return err
	}
	plan.toID(r.name)
	if r.read == nil {
		return nil
	}
	found, err := r.read(ctx, c, plan)
	if err == nil && !found {
		err = fmt.Errorf("the board accepted the change, but does not show it")
	}
	return err
}

func (r *managed[M, P]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.apply(ctx, &call{Board: r.board, diags: &resp.Diagnostics}, &plan, nil)
	if !r.failed(&resp.Diagnostics, "creating", err) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *managed[M, P]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	c := &call{Board: r.board, imported: isImported(ctx, req.Private), diags: &resp.Diagnostics}
	if r.failed(&resp.Diagnostics, "updating", r.apply(ctx, c, &plan, &state)) {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("false"))...)
}

func (r *managed[M, P]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.read == nil {
		return
	}
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.board == nil {
		r.failed(&resp.Diagnostics, "reading", errNoBoard)
		return
	}
	found, err := r.read(ctx, &call{Board: r.board, imported: isImported(ctx, req.Private), diags: &resp.Diagnostics}, &state)
	if r.failed(&resp.Diagnostics, "reading", err) {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *managed[M, P]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.remove == nil {
		return
	}
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := errNoBoard
	if r.board != nil {
		err = r.remove(ctx, &call{Board: r.board, diags: &resp.Diagnostics}, &state)
	}
	r.failed(&resp.Diagnostics, "deleting", err)
}

// ImportState sets what the id says and the defaults, so that a plan after an
// import only shows what really differs. Terraform then reads the rest.
func (r *managed[M, P]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if r.noImport != "" {
		resp.Diagnostics.AddError(fmt.Sprintf("turingpi_%s cannot be imported", r.name), r.noImport)
		return
	}
	known, err := P(new(M)).fromID(req.ID, r.name)
	if r.failed(&resp.Diagnostics, "importing", err) {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	for name, value := range known {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(name), value)...)
	}
	for name, attribute := range r.attributes {
		if value := standard(ctx, attribute); value != nil {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(name), value)...)
		}
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("true"))...)
}

// standard returns the default of an attribute, or nil.
func standard(ctx context.Context, attribute schema.Attribute) attr.Value {
	switch a := attribute.(type) {
	case schema.BoolAttribute:
		if a.Default != nil {
			var resp defaults.BoolResponse
			a.Default.DefaultBool(ctx, defaults.BoolRequest{}, &resp)
			return resp.PlanValue
		}
	case schema.StringAttribute:
		if a.Default != nil {
			var resp defaults.StringResponse
			a.Default.DefaultString(ctx, defaults.StringRequest{}, &resp)
			return resp.PlanValue
		}
	}
	return nil
}

const importedKey = "imported"

func isImported(ctx context.Context, private interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
}) bool {
	value, _ := private.GetKey(ctx, importedKey)
	return string(value) == "true"
}
