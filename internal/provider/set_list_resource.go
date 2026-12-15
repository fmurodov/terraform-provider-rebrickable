package provider

import (
	"context"
	"errors"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/rebrickable"
)

var (
	_ resource.ResourceWithConfigure   = &setListResource{}
	_ resource.ResourceWithImportState = &setListResource{}
)

type setListResource struct {
	client *rebrickable.Client
}

type setListModel struct {
	ID          types.Int64  `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	IsBuildable types.Bool   `tfsdk:"is_buildable"`
}

func newSetListResource() resource.Resource {
	return &setListResource{}
}

func (r *setListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_set_list"
}

func (r *setListResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A set list in your Rebrickable collection. Destroying it also removes the sets in it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Computed:      true,
				Description:   "Set list ID.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the list.",
			},
			"is_buildable": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the sets count towards the parts you can build with. Defaults to `true`.",
			},
		},
	}
}

func (r *setListResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *setListResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan setListModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	list, err := r.client.CreateSetList(ctx, plan.Name.ValueString(), plan.IsBuildable.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Creating set list failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, setListFromAPI(list))...)
}

func (r *setListResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state setListModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	list, err := r.client.GetSetList(ctx, state.ID.ValueInt64())
	if errors.Is(err, rebrickable.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading set list failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, setListFromAPI(list))...)
}

func (r *setListResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan setListModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	id := plan.ID.ValueInt64()
	if err := r.client.UpdateSetList(ctx, id, plan.Name.ValueString(), plan.IsBuildable.ValueBool()); err != nil {
		resp.Diagnostics.AddError("Updating set list failed", err.Error())
		return
	}
	list, err := r.client.GetSetList(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Reading set list failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, setListFromAPI(list))...)
}

func (r *setListResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state setListModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	err := r.client.DeleteSetList(ctx, state.ID.ValueInt64())
	if err != nil && !errors.Is(err, rebrickable.ErrNotFound) {
		resp.Diagnostics.AddError("Deleting set list failed", err.Error())
	}
}

func (r *setListResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "Expected the numeric set list ID, got "+req.ID+".")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func setListFromAPI(l *rebrickable.SetList) setListModel {
	return setListModel{
		ID:          types.Int64Value(l.ID),
		Name:        types.StringValue(l.Name),
		IsBuildable: types.BoolValue(l.IsBuildable),
	}
}
