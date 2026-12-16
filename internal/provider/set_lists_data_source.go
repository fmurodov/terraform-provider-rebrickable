package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/rebrickable"
)

var _ datasource.DataSourceWithConfigure = &setListsDataSource{}

type setListsDataSource struct {
	client *rebrickable.Client
}

type setListsModel struct {
	Lists []setListsItem `tfsdk:"lists"`
}

type setListsItem struct {
	ID          types.Int64  `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	IsBuildable types.Bool   `tfsdk:"is_buildable"`
	Sets        types.Map    `tfsdk:"sets"`
}

func newSetListsDataSource() datasource.DataSource {
	return &setListsDataSource{}
}

func (d *setListsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_set_lists"
}

func (d *setListsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads all set lists of the user with their sets, e.g. to find lists and sets that are not managed in code. Costs one request per list.",
		Attributes: map[string]schema.Attribute{
			"lists": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The user's set lists.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":           schema.Int64Attribute{Computed: true, Description: "Set list ID."},
						"name":         schema.StringAttribute{Computed: true, Description: "Name of the list."},
						"is_buildable": schema.BoolAttribute{Computed: true, Description: "Whether the list counts for build matching."},
						"sets":         schema.MapAttribute{Computed: true, ElementType: types.Int64Type, Description: "Quantity per set number."},
					},
				},
			},
		},
	}
}

func (d *setListsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (d *setListsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	if !requireUserToken(d.client, &resp.Diagnostics) {
		return
	}
	lists, err := d.client.ListSetLists(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading set lists failed", err.Error())
		return
	}

	data := setListsModel{Lists: []setListsItem{}}
	for _, l := range lists {
		sets, err := d.client.SetsInList(ctx, l.ID)
		if err != nil {
			resp.Diagnostics.AddError("Reading set list failed", err.Error())
			return
		}
		quantities := map[string]attr.Value{}
		for num, s := range sets {
			quantities[num] = types.Int64Value(s.Quantity)
		}
		m, diags := types.MapValue(types.Int64Type, quantities)
		resp.Diagnostics.Append(diags...)
		data.Lists = append(data.Lists, setListsItem{
			ID:          types.Int64Value(l.ID),
			Name:        types.StringValue(l.Name),
			IsBuildable: types.BoolValue(l.IsBuildable),
			Sets:        m,
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
