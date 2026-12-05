terraform {
  required_providers {
    ittick = {
      source = "IT-Tick/ittick"
    }
  }
}

# The token comes from ITTICK_TOKEN when left out.
provider "ittick" {}
