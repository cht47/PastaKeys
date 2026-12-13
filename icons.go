package main

// Symbole als SVG: eine Tastatur, über die Spaghetti hängen. Die Farbe der
// Tastatur zeigt im Tray den Zustand; das App-Symbol (Fenster, Dock,
// Benachrichtigungen) hat zusätzlich Tomatensoße, Fleischbällchen und Basilikum.

import "strings"

const (
	colIdle      = "#deddda" // hellgrau – bereit
	colCountdown = "#ff7800" // orange – Vorlauf
	colTyping    = "#e01b24" // rot – tippt gerade
	colApp       = "#3d3846" // dunkel – App-Symbol
)

var stateColors = map[state]string{stIdle: colIdle, stCountdown: colCountdown, stTyping: colTyping}

const iconSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64">
  <!-- Tastatur -->
  <rect x="3" y="27" width="58" height="31" rx="6" fill="{{BODY}}"/>
  <g fill="{{KEYS}}">
    <rect x="8" y="33" width="6" height="6" rx="1.5"/><rect x="17" y="33" width="6" height="6" rx="1.5"/>
    <rect x="26" y="33" width="6" height="6" rx="1.5"/><rect x="35" y="33" width="6" height="6" rx="1.5"/>
    <rect x="44" y="33" width="6" height="6" rx="1.5"/><rect x="53" y="33" width="4" height="6" rx="1.5"/>
    <rect x="8" y="42" width="6" height="6" rx="1.5"/><rect x="17" y="42" width="6" height="6" rx="1.5"/>
    <rect x="26" y="42" width="6" height="6" rx="1.5"/><rect x="35" y="42" width="6" height="6" rx="1.5"/>
    <rect x="44" y="42" width="6" height="6" rx="1.5"/><rect x="53" y="42" width="4" height="6" rx="1.5"/>
    <rect x="17" y="51" width="30" height="4" rx="1.5"/>
  </g>
  <!-- Spaghetti: dunkler Rand, darüber helle Nudel -->
  <g fill="none" stroke-linecap="round" stroke-linejoin="round">
    <g stroke="#b5835a" stroke-width="5">
      <path d="M8 29 C10 15 20 13 22 24 S34 9 38 22 S50 10 56 29"/>
      <path d="M12 28 C16 19 24 18 28 26 S40 14 44 25 S52 20 54 28"/>
      <path d="M18 30 C18 38 13 42 15 50"/>
      <path d="M46 29 C48 37 44 43 47 53"/>
    </g>
    <g stroke="#f9d65c" stroke-width="3">
      <path d="M8 29 C10 15 20 13 22 24 S34 9 38 22 S50 10 56 29"/>
      <path d="M12 28 C16 19 24 18 28 26 S40 14 44 25 S52 20 54 28"/>
      <path d="M18 30 C18 38 13 42 15 50"/>
      <path d="M46 29 C48 37 44 43 47 53"/>
    </g>
  </g>
  {{TOPPING}}
</svg>
`

// Soße, Fleischbällchen und Basilikum – nur im großen App-Symbol.
const iconTopping = `<path d="M22 20 C24 13 40 12 43 19 C45 24 38 27 32 26 C26 27 20 25 22 20 Z" fill="#c01c28"/>
  <circle cx="32" cy="17" r="6.5" fill="#865e3c"/>
  <circle cx="30" cy="15" r="2" fill="#b5835a"/>
  <path d="M37 11 C41 7 46 8 47 10 C44 13 40 13 37 11 Z" fill="#33d17a" stroke="#26a269" stroke-width="0.8"/>`

func iconFor(body string, topping bool) []byte {
	keys := "#77767b"
	if body == colApp {
		keys = "#9a9996"
	}
	t := ""
	if topping {
		t = iconTopping
	}
	return []byte(strings.NewReplacer("{{BODY}}", body, "{{KEYS}}", keys, "{{TOPPING}}", t).Replace(iconSVG))
}

func appIconSVG() []byte         { return iconFor(colApp, true) }
func trayIconSVG(s state) []byte { return iconFor(stateColors[s], false) }
