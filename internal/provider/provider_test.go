// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Acceptance tests run with TF_ACC=1 against the live API on a test site:
// ITTICK_TOKEN (a read-and-write token made with "Allow unattended deletes")
// and ITTICK_TEST_DOMAIN (a throwaway hosting account whose DNS and mail
// IT Tick serves). They change that site; never point them at a real one.
var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"ittick": providerserver.NewProtocol6WithError(New("test")()),
}

func testAccPreCheck(t *testing.T) {
	if os.Getenv("ITTICK_TOKEN") == "" || os.Getenv("ITTICK_TEST_DOMAIN") == "" {
		t.Skip("set ITTICK_TOKEN and ITTICK_TEST_DOMAIN to run acceptance tests")
	}
}

func testDomain() string { return os.Getenv("ITTICK_TEST_DOMAIN") }

// importID builds "<domain>/<attr>" from a resource in state.
func importID(addr, attr string) func(*terraform.State) (string, error) {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return "", fmt.Errorf("%s not in state", addr)
		}
		return rs.Primary.Attributes["domain"] + "/" + rs.Primary.Attributes[attr], nil
	}
}
