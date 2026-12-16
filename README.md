# terraform-provider-rebrickable

OpenTofu and Terraform provider for [Rebrickable](https://rebrickable.com): keep your LEGO set lists as code.

- `rebrickable_set_list`: a set list
- `rebrickable_set_list_set`: a set in a list, with quantity
- `rebrickable_set` (data source): catalog lookup
- `rebrickable_set_lists` (data source): all your lists and sets, to spot ones not in code

Docs are in [docs/](docs/).

## Usage

```hcl
terraform {
  required_providers {
    rebrickable = {
      source = "fmurodov/rebrickable"
    }
  }
}

provider "rebrickable" {}

resource "rebrickable_set_list" "owned" {
  name = "Owned"
}

resource "rebrickable_set_list_set" "owned" {
  for_each = {
    "42116-1" = 1
    "60205-1" = 3
  }

  list_id  = rebrickable_set_list.owned.id
  set_num  = each.key
  quantity = each.value
}
```

Credentials come from the environment:

- `REBRICKABLE_API_KEY`: from [your account settings](https://rebrickable.com/users/settings/#api)
- `REBRICKABLE_USER_TOKEN`, or `REBRICKABLE_USERNAME` and `REBRICKABLE_PASSWORD` to get one at start

Existing lists and sets are adopted with `import` blocks (see the docs).
The API allows one request a second, so the provider spaces all requests 1.1 s apart.
It reads each set list in one go, so a plan takes a few seconds per list, not per set.

## Development

```sh
go test ./...          # needs tofu or terraform; tests use a fake API
go generate ./...      # regenerate docs/
golangci-lint run
```

To try a local build, point a `dev_overrides` block in `~/.tofurc` at `go install`'s output.

Releases: push a `v*` tag; GoReleaser builds and signs them.

Data comes from [Rebrickable](https://rebrickable.com); this project is not affiliated with Rebrickable or the LEGO Group.
