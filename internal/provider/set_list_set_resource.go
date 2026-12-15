package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/rebrickable"
)

var (
	_ resource.ResourceWithConfigure   = &setListSetResource{}
	_ resource.ResourceWithImportState = &setListSetResource{}
)

type setListSetResource struct {
	client *rebrickable.Client
}

type setListSetModel struct {
	ID            types.String `tfsdk:"id"`
	ListID        types.Int64  `tfsdk:"list_id"`
	SetNum        types.String `tfsdk:"set_num"`
	Quantity      types.Int64  `tfsdk:"quantity"`
	IncludeSpares types.Bool   `tfsdk:"include_spares"`
}

func newSetListSetResource() resource.Resource {
	return &setListSetResource{}
}

func (r *setListSetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_set_list_set"
}

func (r *setListSetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A set in one of your Rebrickable set lists.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "`<list_id>/<set_num>`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"list_id": schema.Int64Attribute{
				Required:      true,
				Description:   "ID of the set list.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"set_num": schema.StringAttribute{
				Required:      true,
				Description:   "Set number with its variant, e.g. `42116-1`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"quantity": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(1),
				Validators:  []validator.Int64{int64validator.AtLeast(1)},
				Description: "How many copies you own. Defaults to `1`.",
			},
			"include_spares": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether spare parts count towards your parts. Defaults to `true`.",
			},
		},
	}
}

func (r *setListSetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *setListSetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan setListSetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}
	listID, setNum := plan.ListID.ValueInt64(), plan.SetNum.ValueString()

	// The API ignores an add for a set that is already in the list, so it would
	// silently keep the old quantity.
	_, err := r.client.GetSetInList(ctx, listID, setNum)
	if err == nil {
		resp.Diagnostics.AddError("Set already in list",
			fmt.Sprintf("%s is already in set list %d. Import it with ID %d/%s.", setNum, listID, listID, setNum))
		return
	}
	if !errors.Is(err, rebrickable.ErrNotFound) {
		resp.Diagnostics.AddError("Reading set list failed", err.Error())
		return
	}

	if err := r.client.AddSetToList(ctx, listID, apiSetListSet(plan)); err != nil {
		resp.Diagnostics.AddError("Adding set failed", err.Error())
		return
	}
	r.readInto(ctx, listID, setNum, &resp.State, &resp.Diagnostics)
}

func (r *setListSetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state setListSetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	s, err := r.client.GetSetInList(ctx, state.ListID.ValueInt64(), state.SetNum.ValueString())
	if errors.Is(err, rebrickable.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading set failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, setListSetFromAPI(state.ListID.ValueInt64(), s))...)
}

func (r *setListSetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan setListSetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	if err := r.client.UpdateSetInList(ctx, plan.ListID.ValueInt64(), apiSetListSet(plan)); err != nil {
		resp.Diagnostics.AddError("Updating set failed", err.Error())
		return
	}
	r.readInto(ctx, plan.ListID.ValueInt64(), plan.SetNum.ValueString(), &resp.State, &resp.Diagnostics)
}

func (r *setListSetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state setListSetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !requireUserToken(r.client, &resp.Diagnostics) {
		return
	}

	// Already gone when its list was destroyed first.
	err := r.client.RemoveSetFromList(ctx, state.ListID.ValueInt64(), state.SetNum.ValueString())
	if err != nil && !errors.Is(err, rebrickable.ErrNotFound) {
		resp.Diagnostics.AddError("Removing set failed", err.Error())
	}
}

func (r *setListSetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	listPart, setNum, ok := strings.Cut(req.ID, "/")
	listID, err := strconv.ParseInt(listPart, 10, 64)
	if !ok || err != nil || setNum == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Expected <list_id>/<set_num>, e.g. 123/42116-1, got "+req.ID+".")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, setListSetModel{
		ID:            types.StringValue(req.ID),
		ListID:        types.Int64Value(listID),
		SetNum:        types.StringValue(setNum),
		Quantity:      types.Int64Null(),
		IncludeSpares: types.BoolNull(),
	})...)
}

func (r *setListSetResource) readInto(ctx context.Context, listID int64, setNum string, state *tfsdk.State, diags *diag.Diagnostics) {
	s, err := r.client.GetSetInList(ctx, listID, setNum)
	if err != nil {
		diags.AddError("Reading set failed", err.Error())
		return
	}
	diags.Append(state.Set(ctx, setListSetFromAPI(listID, s))...)
}

func apiSetListSet(m setListSetModel) rebrickable.SetListSet {
	return rebrickable.SetListSet{
		Quantity:      m.Quantity.ValueInt64(),
		IncludeSpares: m.IncludeSpares.ValueBool(),
		Set:           rebrickable.Set{SetNum: m.SetNum.ValueString()},
	}
}

func setListSetFromAPI(listID int64, s *rebrickable.SetListSet) setListSetModel {
	return setListSetModel{
		ID:            types.StringValue(fmt.Sprintf("%d/%s", listID, s.Set.SetNum)),
		ListID:        types.Int64Value(listID),
		SetNum:        types.StringValue(s.Set.SetNum),
		Quantity:      types.Int64Value(s.Quantity),
		IncludeSpares: types.BoolValue(s.IncludeSpares),
	}
}
