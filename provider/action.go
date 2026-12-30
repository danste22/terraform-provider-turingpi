package provider

import (
	"context"
	"reflect"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// fired is what every action has. An action does something when it is created
// and when a trigger changes; there is nothing on the board to read back.
type fired struct {
	Triggers map[string]*string `tfsdk:"triggers"`
	LastRun  types.String       `tfsdk:"last_run"`
}

func (f *fired) events() *fired { return f }

type actionModel[M any] interface {
	model[M]
	events() *fired
}

// action is a definition with run instead of write.
type action[M any, P actionModel[M]] struct {
	definition[M, P]
	run func(ctx context.Context, c *call, plan P) error
	// same says whether an update leaves alone what the action depends on,
	// besides the triggers.
	same func(plan, state P) bool
	// keep copies what an earlier run found out.
	keep func(plan, state P)
}

func (a action[M, P]) resource() resource.Resource {
	if a.attributes == nil {
		a.attributes = attributes{}
	}
	if a.attributes["triggers"] == nil {
		a.attributes["triggers"] = schema.MapAttribute{Optional: true, ElementType: types.StringType, Description: aboutTriggers}
	}
	a.attributes["last_run"] = schema.StringAttribute{Computed: true, Description: "When this last ran. Empty after an import."}
	a.write = func(ctx context.Context, c *call, plan, state P) error {
		if state != nil {
			changed := !reflect.DeepEqual(plan.events().Triggers, state.events().Triggers) || a.same != nil && !a.same(plan, state)
			if c.imported || !changed {
				plan.events().LastRun = state.events().LastRun
				if a.keep != nil {
					a.keep(plan, state)
				}
				return nil
			}
		}
		if err := a.run(ctx, c, plan); err != nil {
			return err
		}
		plan.events().LastRun = types.StringValue(time.Now().UTC().Format(time.RFC3339))
		return nil
	}
	return a.definition.resource()
}

const aboutTriggers = "Any values. When one changes, this runs again."
