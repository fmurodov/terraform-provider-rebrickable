data "rebrickable_set" "loader" {
  set_num = "42116-1"
}

output "loader" {
  value = "${data.rebrickable_set.loader.name} (${data.rebrickable_set.loader.year})"
}
