// Package provider implements the Rebrickable provider.
package provider

import (
	"context"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/rebrickable"
)

var _ provider.Provider = &rebrickableProvider{}

type rebrickableProvider struct {
	version  string
	baseURL  string        // overridden in tests
	interval time.Duration // zero in tests
}

type providerModel struct {
	APIKey    types.String `tfsdk:"api_key"`
	UserToken types.String `tfsdk:"user_token"`
	Username  types.String `tfsdk:"username"`
	Password  types.String `tfsdk:"password"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &rebrickableProvider{version: version, baseURL: rebrickable.DefaultBaseURL, interval: rebrickable.DefaultInterval}
	}
}

func (p *rebrickableProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "rebrickable"
	resp.Version = p.version
}

func (p *rebrickableProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage your [Rebrickable](https://rebrickable.com) set lists.",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				Description: "API key from your Rebrickable account settings. Can also be set with `REBRICKABLE_API_KEY`.",
				Optional:    true,
				Sensitive:   true,
			},
			"user_token": schema.StringAttribute{
				Description: "User token, needed for set lists. Can also be set with `REBRICKABLE_USER_TOKEN`. " +
					"If unset, `username` and `password` are exchanged for one.",
				Optional:  true,
				Sensitive: true,
			},
			"username": schema.StringAttribute{
				Description: "Rebrickable username or email. Can also be set with `REBRICKABLE_USERNAME`.",
				Optional:    true,
			},
			"password": schema.StringAttribute{
				Description: "Rebrickable password. Can also be set with `REBRICKABLE_PASSWORD`.",
				Optional:    true,
				Sensitive:   true,
			},
		},
	}
}

func (p *rebrickableProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiKey := valueOrEnv(cfg.APIKey, "REBRICKABLE_API_KEY")
	if apiKey == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "Missing API key",
			"Set api_key in the provider block or the REBRICKABLE_API_KEY environment variable.")
		return
	}

	client := rebrickable.New(apiKey, "terraform-provider-rebrickable/"+p.version)
	client.BaseURL = p.baseURL
	client.Interval = p.interval
	client.UserToken = valueOrEnv(cfg.UserToken, "REBRICKABLE_USER_TOKEN")

	username := valueOrEnv(cfg.Username, "REBRICKABLE_USERNAME")
	password := valueOrEnv(cfg.Password, "REBRICKABLE_PASSWORD")
	if client.UserToken == "" && username != "" && password != "" {
		if err := client.Login(ctx, username, password); err != nil {
			resp.Diagnostics.AddError("Rebrickable login failed", err.Error())
			return
		}
	}

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *rebrickableProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newSetListResource,
		newSetListSetResource,
	}
}

func (p *rebrickableProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newSetDataSource,
		newSetListsDataSource,
	}
}

func valueOrEnv(v types.String, env string) string {
	if !v.IsNull() && !v.IsUnknown() {
		return v.ValueString()
	}
	return os.Getenv(env)
}

// clientFrom returns the configured client, or nil before Configure has run.
func clientFrom(data any, diags interface{ AddError(string, string) }) *rebrickable.Client {
	if data == nil {
		return nil
	}
	c, ok := data.(*rebrickable.Client)
	if !ok {
		diags.AddError("Unexpected provider data", "This is a bug in the provider.")
		return nil
	}
	return c
}

// requireUserToken reports a clear error when set lists are used without a user token.
func requireUserToken(c *rebrickable.Client, diags interface{ AddError(string, string) }) bool {
	if c.UserToken == "" {
		diags.AddError("Missing user token",
			"Set lists need user_token (REBRICKABLE_USER_TOKEN), or username and password, in the provider configuration.")
		return false
	}
	return true
}
