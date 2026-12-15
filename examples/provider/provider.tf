terraform {
  required_providers {
    rebrickable = {
      source = "fmurodov/rebrickable"
    }
  }
}

# Credentials from REBRICKABLE_API_KEY and REBRICKABLE_USER_TOKEN.
provider "rebrickable" {}
