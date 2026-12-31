// Package rules defines the settings shared by the lobby and the simulation.
package rules

import (
	"errors"
	"fmt"
	"math"

	"github.com/wiktor-jedski/achtung/internal/wire"
)

var definitions = []*wire.Rule{
	{Key: "target", Label: "Target score", Min: 1, Initial: 10, Max: 100, Step: 1},
	{Key: "lead", Label: "Winning lead", Min: 1, Initial: 1, Max: 10, Step: 1},
	{Key: "crossing", Label: "Crossing time (s)", Min: 4, Initial: 8, Max: 20, Step: 1},
	{Key: "turn", Label: "Turn rate (°/s)", Min: 90, Initial: 180, Max: 360, Step: 15},
	{Key: "diameter", Label: "Head diameter (%)", Min: .5, Initial: 1, Max: 2, Step: .25},
	{Key: "gapWidth", Label: "Gap width (diameters)", Min: 1, Initial: 2, Max: 5, Step: .5},
	{Key: "gapInterval", Label: "Gap interval (diameters)", Min: 10, Initial: 30, Max: 100, Step: 5},
	{Key: "warmup", Label: "Warm-up (s)", Min: 1, Initial: 3, Max: 10, Step: 1},
	{Key: "firstSpawn", Label: "First pickup delay (s)", Min: 0, Initial: 3, Max: 15, Step: 1},
	{Key: "spawnInterval", Label: "Spawn interval (s)", Min: 1, Initial: 3, Max: 15, Step: 1},
	{Key: "pickupLimit", Label: "Pickup limit", Min: 1, Initial: 5, Max: 20, Step: 1},
	{Key: "lifetime", Label: "Pickup lifetime (s)", Min: 5, Initial: 15, Max: 60, Step: 5},
	duration("larger", wire.Effect_LARGER, 8),
	duration("smaller", wire.Effect_SMALLER, 8),
	duration("reverse", wire.Effect_REVERSE, 5),
	duration("shield", wire.Effect_SHIELD, 5),
	duration("open", wire.Effect_OPEN, 10),
	duration("faster", wire.Effect_FASTER, 8),
	duration("slower", wire.Effect_SLOWER, 8),
	duration("gaps", wire.Effect_GAPS, 8),
	{Key: "largerFactor", Label: "Size multiplier", Effect: wire.Effect_LARGER, Min: 1.25, Initial: 1.5, Max: 3, Step: .25},
	{Key: "smallerFactor", Label: "Size multiplier", Effect: wire.Effect_SMALLER, Min: .25, Initial: .5, Max: .75, Step: .25},
	{Key: "fasterFactor", Label: "Speed multiplier", Effect: wire.Effect_FASTER, Min: 1.25, Initial: 1.5, Max: 3, Step: .25},
	{Key: "slowerFactor", Label: "Speed multiplier", Effect: wire.Effect_SLOWER, Min: .25, Initial: .5, Max: .75, Step: .25},
	{Key: "gapsFactor", Label: "Gap frequency multiplier", Effect: wire.Effect_GAPS, Min: 1.5, Initial: 2, Max: 5, Step: .5},
}

func duration(key string, effect wire.Effect, seconds float64) *wire.Rule {
	return &wire.Rule{Key: key + "Seconds", Label: "Duration (s)", Effect: effect, Min: 1, Initial: seconds, Max: 30, Step: 1}
}

// Definitions returns the immutable limits advertised at admission.
func Definitions() []*wire.Rule { return definitions }

func Defaults() *wire.Settings {
	s := &wire.Settings{Values: make(map[string]float64, len(definitions)), Pickups: true}
	for _, rule := range definitions {
		s.Values[rule.Key] = rule.Initial
	}
	for effect := wire.Effect_LARGER; effect <= wire.Effect_CLEAR; effect++ {
		s.Enabled = append(s.Enabled, effect)
	}
	return s
}

func Validate(s *wire.Settings) error {
	if len(s.GetValues()) != len(definitions) {
		return errors.New("Send all match settings.")
	}
	for _, rule := range definitions {
		v, ok := s.Values[rule.Key]
		if !ok || v < rule.Min || v > rule.Max || math.Mod(v-rule.Min, rule.Step) != 0 {
			return fmt.Errorf("Invalid setting: %s.", rule.Label)
		}
	}
	var enabled [wire.Effect_CLEAR + 1]bool
	for _, effect := range s.Enabled {
		if effect < wire.Effect_LARGER || effect > wire.Effect_CLEAR || enabled[effect] {
			return errors.New("Invalid pickup selection.")
		}
		enabled[effect] = true
	}
	interval, width := s.Values["gapInterval"], 1.0
	if s.Pickups && enabled[wire.Effect_GAPS] {
		interval /= s.Values["gapsFactor"]
	}
	if s.Pickups && enabled[wire.Effect_LARGER] {
		width = s.Values["largerFactor"]
	}
	if interval <= s.Values["gapWidth"]+width {
		return errors.New("Increase the gap interval or reduce the gap width or pickup strength.")
	}
	return nil
}
