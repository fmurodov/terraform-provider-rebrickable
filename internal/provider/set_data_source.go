package provider

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/rebrickable"
)

var _ datasource.DataSourceWithConfigure = &setDataSource{}

type setDataSource struct {
	client *rebrickable.Client
}

type setModel struct {
	SetNum    types.String `tfsdk:"set_num"`
	Name      types.String `tfsdk:"name"`
	Year      types.Int64  `tfsdk:"year"`
	ThemeID   types.Int64  `tfsdk:"theme_id"`
	NumParts  types.Int64  `tfsdk:"num_parts"`
	SetImgURL types.String `tfsdk:"set_img_url"`
	SetURL    types.String `tfsdk:"set_url"`
}

func newSetDataSource() datasource.DataSource {
	return &setDataSource{}
}

func (d *setDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_set"
}

func (d *setDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up a set in the Rebrickable catalog. Needs only the API key.",
		Attributes: map[string]schema.Attribute{
			"set_num":     schema.StringAttribute{Required: true, Description: "Set number with its variant, e.g. `42116-1`."},
			"name":        schema.StringAttribute{Computed: true, Description: "Set name."},
			"year":        schema.Int64Attribute{Computed: true, Description: "Release year."},
			"theme_id":    schema.Int64Attribute{Computed: true, Description: "Rebrickable theme ID."},
			"num_parts":   schema.Int64Attribute{Computed: true, Description: "Number of parts."},
			"set_img_url": schema.StringAttribute{Computed: true, Description: "Image URL."},
			"set_url":     schema.StringAttribute{Computed: true, Description: "Rebrickable page of the set."},
		},
	}
}

func (d *setDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (d *setDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data setModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	set, err := d.client.GetSet(ctx, data.SetNum.ValueString())
	if errors.Is(err, rebrickable.ErrNotFound) {
		resp.Diagnostics.AddError("Set not found", "No set "+data.SetNum.ValueString()+" on Rebrickable. Set numbers need their variant, e.g. 42116-1.")
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading set failed", err.Error())
		return
	}

	data.Name = types.StringValue(set.Name)
	data.Year = types.Int64Value(set.Year)
	data.ThemeID = types.Int64Value(set.ThemeID)
	data.NumParts = types.Int64Value(set.NumParts)
	data.SetImgURL = types.StringValue(set.SetImgURL)
	data.SetURL = types.StringValue(set.SetURL)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
