package provider

import (
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// factories serves the provider in-process against a fake API.
func factories(t *testing.T) map[string]func() (tfprotov6.ProviderServer, error) {
	url := newFakeAPI(t)
	return map[string]func() (tfprotov6.ProviderServer, error){
		"rebrickable": providerserver.NewProtocol6WithError(&rebrickableProvider{version: "test", baseURL: url}),
	}
}

const providerConfig = `
provider "rebrickable" {
  api_key  = "test-key"
  username = "brick"
  password = "secret"
}
`

func TestSetDataSource(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(t),
		Steps: []resource.TestStep{{
			Config: `
provider "rebrickable" {
  api_key = "test-key"
}

data "rebrickable_set" "loader" {
  set_num = "42116-1"
}
`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.rebrickable_set.loader", tfjsonpath.New("name"), knownvalue.StringExact("Skid Steer Loader")),
				statecheck.ExpectKnownValue("data.rebrickable_set.loader", tfjsonpath.New("num_parts"), knownvalue.Int64Exact(140)),
			},
		}},
	})
}

func TestSetListAndSets(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(t),
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "rebrickable_set_list" "owned" {
  name = "Owned"
}

resource "rebrickable_set_list_set" "loader" {
  list_id = rebrickable_set_list.owned.id
  set_num = "42116-1"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("rebrickable_set_list.owned", tfjsonpath.New("is_buildable"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("rebrickable_set_list_set.loader", tfjsonpath.New("quantity"), knownvalue.Int64Exact(1)),
					statecheck.ExpectKnownValue("rebrickable_set_list_set.loader", tfjsonpath.New("id"), knownvalue.StringExact("101/42116-1")),
				},
			},
			{
				Config: providerConfig + `
resource "rebrickable_set_list" "owned" {
  name         = "Owned sets"
  is_buildable = false
}

resource "rebrickable_set_list_set" "loader" {
  list_id        = rebrickable_set_list.owned.id
  set_num        = "42116-1"
  quantity       = 3
  include_spares = false
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("rebrickable_set_list.owned", tfjsonpath.New("name"), knownvalue.StringExact("Owned sets")),
					statecheck.ExpectKnownValue("rebrickable_set_list.owned", tfjsonpath.New("id"), knownvalue.Int64Exact(101)),
					statecheck.ExpectKnownValue("rebrickable_set_list_set.loader", tfjsonpath.New("quantity"), knownvalue.Int64Exact(3)),
					statecheck.ExpectKnownValue("rebrickable_set_list_set.loader", tfjsonpath.New("include_spares"), knownvalue.Bool(false)),
				},
			},
			{
				ResourceName:      "rebrickable_set_list.owned",
				ImportState:       true,
				ImportStateId:     "101",
				ImportStateVerify: true,
			},
			{
				ResourceName:      "rebrickable_set_list_set.loader",
				ImportState:       true,
				ImportStateId:     "101/42116-1",
				ImportStateVerify: true,
			},
		},
	})
}

func TestQuantityAtLeastOne(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(t),
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "rebrickable_set_list_set" "loader" {
  list_id  = 101
  set_num  = "42116-1"
  quantity = 0
}
`,
			ExpectError: regexp.MustCompile(`at least 1`),
		}},
	})
}

func TestSetListsDataSource(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(t),
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "rebrickable_set_list" "owned" {
  name = "Owned"
}

resource "rebrickable_set_list_set" "loader" {
  list_id  = rebrickable_set_list.owned.id
  set_num  = "42116-1"
  quantity = 2
}
`,
			},
			{
				Config: providerConfig + `
resource "rebrickable_set_list" "owned" {
  name = "Owned"
}

resource "rebrickable_set_list_set" "loader" {
  list_id  = rebrickable_set_list.owned.id
  set_num  = "42116-1"
  quantity = 2
}

` + readExample(t, "data-sources/rebrickable_set_lists/data-source.tf"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.rebrickable_set_lists.all", tfjsonpath.New("lists"), knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							"id":           knownvalue.Int64Exact(101),
							"name":         knownvalue.StringExact("Owned"),
							"is_buildable": knownvalue.Bool(true),
							"sets":         knownvalue.MapExact(map[string]knownvalue.Check{"42116-1": knownvalue.Int64Exact(2)}),
						}),
					})),
				},
			},
		},
	})
}

func readExample(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile("../../examples/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
