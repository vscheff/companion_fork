package companion

import (
	"regexp"
	"strings"
	"testing"
)

var combatLeakedNameRe = regexp.MustCompile(`Player-[0-9]+-[0-9A-Fa-f]+,"[^"]`)

func assertNoCombatPlayerNames(t *testing.T, out []byte) {
	t.Helper()
	if m := combatLeakedNameRe.FindAll(out, -1); len(m) > 0 {
		t.Fatalf("player name follows a player GUID %d times:\n%s", len(m), out)
	}
}

func TestFilterCombatLogBlanksAbsorbCasterNames(t *testing.T) {
	mob := `Creature-0-6805-36-105401-641-00030AF5F9,"Goblin Woodcarver",0xa48,0x80000000`
	safeMob := mob
	for _, tc := range []struct {
		name, target, caster, safeTarget, safeCaster, prefix string
	}{
		{"melee absorb, anonymous caster",
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"SyntheticPriest-ExampleRealm-Normal-US",0x512,0x80000000`,
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"",0x512,0x80000000`, ""},
		{"spell absorb, anonymous caster",
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"SyntheticPriest-ExampleRealm-Normal-US",0x512,0x80000000`,
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"",0x512,0x80000000`, `6660,"Shoot",0x1,`},
		{"melee absorb, real caster GUID",
			`Player-9001-0AA10002,"SyntheticTarget-ExampleRealm",0x512,0x80000000`, `Player-9001-0AA10003,"SyntheticPriest-ExampleRealm-Normal-US",0x514,0x80000000`,
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"",0x514,0x80000000`, ""},
		{"spell absorb, real caster GUID",
			`Player-9001-0AA10002,"SyntheticTarget-ExampleRealm",0x512,0x80000000`, `Player-9001-0AA10003,"SyntheticPriest-ExampleRealm-Normal-US",0x514,0x80000000`,
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"",0x514,0x80000000`, `19816,"Fireball",0x4,`},
		{"self-shielded target",
			`Player-9001-0AA10002,"SyntheticTarget-ExampleRealm",0x512,0x80000000`, `Player-9001-0AA10002,"SyntheticTarget-ExampleRealm",0x512,0x80000000`,
			`Player-0-00000000,"",0x512,0x80000000`, `Player-0-00000000,"",0x512,0x80000000`, `19816,"Fireball",0x4,`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shield := `592,"Power Word: Shield",0x2,54,64,nil`
			in := redactionHeader + combatRedactionRecord("SPELL_ABSORBED", mob, tc.target, tc.prefix+tc.caster+","+shield)
			want := redactionHeader + combatRedactionRecord("SPELL_ABSORBED", safeMob, tc.safeTarget, tc.prefix+tc.safeCaster+","+shield)
			got, n, err := FilterCombatLog(strings.NewReader(in))
			if err != nil || n != 1 || string(got) != want {
				t.Fatalf("got %d events (%v):\n%s\nwant:\n%s", n, err, got, want)
			}
			assertNoCombatPlayerNames(t, got)
		})
	}
}

func TestFilterCombatLogBlanksNamesAfterClassTags(t *testing.T) {
	mob := `Creature-0-6805-36-105401-641-00030AF5F9,"Goblin Woodcarver",0xa48,0x80000000`
	priest := `Player-9001-0AA10003,"SyntheticPriest-ExampleRealm",0x514,0x80000000`
	in := redactionHeader +
		combatRedactionRecord("SPELL_CAST_SUCCESS", priest, mob, `10901,"Power Word: Shield",0x2,`+redactionNPCStats) +
		combatRedactionRecord("SPELL_ABSORBED", mob, priest, `6660,"Shoot",0x1,`+priest+`,592,"Power Word: Shield",0x2,54,64,nil`)
	got, _, err := filterCombatLog(strings.NewReader(in), nil)
	if err != nil {
		t.Fatal(err)
	}
	assertNoCombatPlayerNames(t, got)
	if !strings.Contains(string(got), `SPELL_ABSORBED,`+mob+`,Player-0-00000005,"",0x514,0x80000000,6660,"Shoot",0x1,Player-0-00000005,"",0x514`) {
		t.Fatalf("class tag lost or name kept:\n%s", got)
	}
}

func TestBlankCombatPlayerNamesAnyPosition(t *testing.T) {
	for _, guid := range []string{"Player-0-00000000", "Player-0-00000005", "Player-9001-0AA10003", anonymousPet, combatClassGUID(8)} {
		f := []string{"SPELL_ABSORBED", "Creature-0-1-2-3-4-5", `"Mob"`, "0x0", "0x0", "1", `"Spell"`, "0x1", guid, `"SyntheticName-ExampleRealm-Normal-US"`, "0x512", "0x0"}
		blankCombatPlayerNames(f)
		if f[8] != guid || f[9] != `""` || f[2] != `"Mob"` || f[6] != `"Spell"` {
			t.Fatalf("%s: got %q", guid, f)
		}
	}
}

func TestFilterCombatLogNeverKeepsPlayerNames(t *testing.T) {
	players := []string{redactionSource, redactionTarget, redactionCaster,
		`Player-0-00000000,"SyntheticAnon-ExampleRealm-Normal-US",0x512,0x80000000`,
		`Player-0-00000003,"SyntheticTagged-ExampleRealm-Normal-US",0x512,0x80000000`}
	var in strings.Builder
	in.WriteString(redactionHeader)
	for _, p := range players {
		for _, q := range players {
			in.WriteString(combatRedactionRecord("SPELL_ABSORBED", redactionNPC, p, q+","+redactionShield+",25"))
			in.WriteString(combatRedactionRecord("SPELL_ABSORBED", redactionNPC, p, redactionSpell+","+q+","+redactionShield+",25,30,nil"))
			in.WriteString(combatRedactionRecord("SPELL_ABSORBED", p, redactionNPC, redactionSpell+","+q+","+redactionShield+",25"))
		}
		in.WriteString(combatRedactionRecord("SPELL_DAMAGE", p, redactionNPC, redactionSpell+","+redactionNPCStats+","+redactionDamage))
		in.WriteString(combatRedactionRecord("SWING_MISSED", redactionNPC, p, "DODGE,nil"))
		in.WriteString(combatRedactionRecord("SPELL_AURA_APPLIED", p, redactionNPC, redactionSpell+",DEBUFF"))
	}
	got, n, err := FilterCombatLog(strings.NewReader(in.String()))
	if err != nil || n == 0 {
		t.Fatalf("got %d events (%v)", n, err)
	}
	assertNoCombatPlayerNames(t, got)
	if strings.Contains(string(got), "Synthetic") {
		t.Fatalf("a synthetic player name survived:\n%s", got)
	}
}
