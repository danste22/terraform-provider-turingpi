package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/answers"
	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmcapi"
)

// answer is a data source that shows what the board answers to one GET. Its
// attributes, their types and descriptions come from bmcd's API description.
type answer struct {
	name      string
	about     string
	operation string
	// list names the attribute for an answer that is a list.
	list string
	// extra are arguments; get can read them.
	extra map[string]schema.Attribute
	get   func(ctx context.Context, board *bmcapi.Board, config argument) ([]byte, error)

	board *bmcapi.Board
}

// argument reads an argument of the data source.
type argument interface {
	GetAttribute(ctx context.Context, path path.Path, target any) diag.Diagnostics
}

type httpAnswer interface {
	StatusCode() int
	GetBody() []byte
}

// ask fits a generated call into answer.get.
func ask[R httpAnswer](call func(*bmcapi.Board, context.Context, ...bmcapi.RequestEditorFn) (R, error)) func(context.Context, *bmcapi.Board, argument) ([]byte, error) {
	return func(ctx context.Context, board *bmcapi.Board, _ argument) ([]byte, error) {
		return body(call(board, ctx))
	}
}

func body[R httpAnswer](resp R, err error) ([]byte, error) {
	if err := bmcapi.Done(resp, err); err != nil {
		return nil, err
	}
	return resp.GetBody(), nil
}

func (a *answer) new() datasource.DataSource { out := *a; return &out }

func (a *answer) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + a.name
}

func (a *answer) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	a.board, _ = req.ProviderData.(*bmcapi.Board)
}

// shape is the answer as an object. What is not an object gets a name.
func (a *answer) shape() *answers.Shape {
	shape := answers.Of(a.operation)
	switch {
	case a.list != "":
		return &answers.Shape{Kind: answers.Object, Fields: map[string]*answers.Shape{a.list: shape}}
	case shape.Kind == answers.JSON:
		return &answers.Shape{Kind: answers.Object, Fields: map[string]*answers.Shape{
			"document": {Kind: answers.JSON, About: "The answer of the board as JSON. bmcd does not describe its fields."}}}
	}
	return shape
}

func (a *answer) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: a.about, Attributes: fields(a.shape())}
	for name, attribute := range a.extra {
		resp.Schema.Attributes[name] = attribute
	}
}

func (a *answer) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	failed := "Error reading turingpi_" + a.name
	if a.board == nil {
		resp.Diagnostics.AddError(failed, errNoBoard.Error())
		return
	}
	raw, err := a.get(ctx, a.board, req.Config)
	if err != nil {
		resp.Diagnostics.AddError(failed, err.Error())
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var have any
	if err := decoder.Decode(&have); err != nil {
		resp.Diagnostics.AddError(failed, "The board did not send JSON: "+err.Error())
		return
	}
	shape := a.shape()
	if a.list != "" {
		have = values{a.list: have}
	} else if shape.Fields["document"] != nil {
		have = values{"document": have}
	}
	resp.State.Raw = req.Config.Raw // the arguments
	for name, field := range shape.Fields {
		object, _ := have.(values)
		value, err := convert(field, object[name])
		if err != nil {
			resp.Diagnostics.AddError(failed, fmt.Sprintf("%s: %v", name, err))
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(name), value)...)
	}
}

func fields(shape *answers.Shape) map[string]schema.Attribute {
	out := map[string]schema.Attribute{}
	for name, field := range shape.Fields {
		out[name] = computed(field)
	}
	return out
}

func computed(shape *answers.Shape) schema.Attribute {
	about := shape.About
	switch shape.Kind {
	case answers.Object:
		return schema.SingleNestedAttribute{Computed: true, Description: about, Attributes: fields(shape)}
	case answers.List:
		if shape.Item.Kind == answers.Object {
			return schema.ListNestedAttribute{Computed: true, Description: about, NestedObject: schema.NestedAttributeObject{Attributes: fields(shape.Item)}}
		}
		return schema.ListAttribute{Computed: true, Description: about, ElementType: typeOf(shape.Item)}
	case answers.Map:
		if shape.Item.Kind == answers.Object {
			return schema.MapNestedAttribute{Computed: true, Description: about, NestedObject: schema.NestedAttributeObject{Attributes: fields(shape.Item)}}
		}
		return schema.MapAttribute{Computed: true, Description: about, ElementType: typeOf(shape.Item)}
	case answers.Integer:
		return schema.Int64Attribute{Computed: true, Description: about}
	case answers.Number:
		return schema.Float64Attribute{Computed: true, Description: about}
	case answers.Boolean:
		return schema.BoolAttribute{Computed: true, Description: about}
	default:
		return schema.StringAttribute{Computed: true, Description: about}
	}
}

func typeOf(shape *answers.Shape) attr.Type {
	switch shape.Kind {
	case answers.Object:
		return types.ObjectType{AttrTypes: typesOf(shape)}
	case answers.List:
		return types.ListType{ElemType: typeOf(shape.Item)}
	case answers.Map:
		return types.MapType{ElemType: typeOf(shape.Item)}
	case answers.Integer:
		return types.Int64Type
	case answers.Number:
		return types.Float64Type
	case answers.Boolean:
		return types.BoolType
	default:
		return types.StringType
	}
}

func typesOf(shape *answers.Shape) map[string]attr.Type {
	out := map[string]attr.Type{}
	for name, field := range shape.Fields {
		out[name] = typeOf(field)
	}
	return out
}

// convert turns decoded JSON into a Terraform value. What the board leaves out
// is null; a field that has another type than described is an error.
func convert(shape *answers.Shape, have any) (attr.Value, error) {
	kind := typeOf(shape)
	if have == nil {
		return null(kind), nil
	}
	switch shape.Kind {
	case answers.JSON:
		return encode(have), nil
	case answers.Object:
		if object, is := have.(values); is {
			parts := map[string]attr.Value{}
			for name, field := range shape.Fields {
				value, err := convert(field, object[name])
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				parts[name] = value
			}
			return types.ObjectValueMust(typesOf(shape), parts), nil
		}
	case answers.List:
		if items, is := have.([]any); is {
			parts := make([]attr.Value, len(items))
			for i, item := range items {
				value, err := convert(shape.Item, item)
				if err != nil {
					return nil, fmt.Errorf("[%d]: %w", i, err)
				}
				parts[i] = value
			}
			return types.ListValueMust(typeOf(shape.Item), parts), nil
		}
	case answers.Map:
		if object, is := have.(values); is {
			parts := map[string]attr.Value{}
			for name, item := range object {
				value, err := convert(shape.Item, item)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				parts[name] = value
			}
			return types.MapValueMust(typeOf(shape.Item), parts), nil
		}
	case answers.String:
		if text, is := have.(string); is {
			return types.StringValue(text), nil
		}
	case answers.Boolean:
		if value, is := have.(bool); is {
			return types.BoolValue(value), nil
		}
	case answers.Integer:
		if number, is := have.(json.Number); is {
			if value, err := number.Int64(); err == nil {
				return types.Int64Value(value), nil
			}
		}
	case answers.Number:
		if number, is := have.(json.Number); is {
			if value, err := number.Float64(); err == nil {
				return types.Float64Value(value), nil
			}
		}
	}
	return nil, fmt.Errorf("the board sent %.60v, which is not the %s that bmcd describes", have, shape.Kind)
}

func null(kind attr.Type) attr.Value {
	switch kind := kind.(type) {
	case types.ObjectType:
		return types.ObjectNull(kind.AttrTypes)
	case types.ListType:
		return types.ListNull(kind.ElemType)
	case types.MapType:
		return types.MapNull(kind.ElemType)
	}
	switch kind {
	case types.Int64Type:
		return types.Int64Null()
	case types.Float64Type:
		return types.Float64Null()
	case types.BoolType:
		return types.BoolNull()
	default:
		return types.StringNull()
	}
}
