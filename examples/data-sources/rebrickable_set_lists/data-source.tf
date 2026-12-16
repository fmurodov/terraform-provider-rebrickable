data "rebrickable_set_lists" "all" {}

# Sets per list name, as kept in code.
locals {
  sets = {
    Owned = { "42116-1" = 1 }
  }

  unmanaged = flatten([
    for l in data.rebrickable_set_lists.all.lists : [
      for s in setsubtract(keys(l.sets), keys(lookup(local.sets, l.name, {}))) : "${l.name}/${s}"
    ]
  ])
}

# Warn about sets added on the website but not in code.
check "unmanaged_sets" {
  assert {
    condition     = length(local.unmanaged) == 0
    error_message = "Not in code: ${join(", ", local.unmanaged)}"
  }
}
