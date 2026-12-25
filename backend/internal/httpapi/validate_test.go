package httpapi

import (
	"testing"
)

func TestValidateInitialStateRejectsNegative(t *testing.T) {
	_, err := validateInitialState([]byte(`{"tick":0,"factions":[{"id":"f1","name":"A","population":-1,"food":0,"energy":0,"materials":0,"technology":0,"stability":0}]}`))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateInitialStateAcceptsDefault(t *testing.T) {
	b, err := validateInitialState(nil)
	if err != nil { t.Fatal(err) }
	if len(b) == 0 { t.Fatal("expected default state") }
}

func TestNormalizeRulesRejectsInvalid(t *testing.T) {
	_, err := normalizeRulesJSON([]byte(`{"base":{"food_prod_per_pop":-1,"food_cons_per_pop":1,"energy_prod_per_pop":1,"energy_cons_per_pop":1,"materials_prod_div_pop":10,"pop_growth_bp":100,"pop_decline_bp":200,"shortage_stability_pen":20,"normal_stability_recovery":5,"technology_modifier_bp":10000},"conditional":[]}`))
	if err == nil { t.Fatal("expected error") }
}
