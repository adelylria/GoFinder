package global

import "time"

var UIInteractionDelay time.Duration = 100 * time.Millisecond

// IconRefreshInterval es cada cuánto se refresca la lista mientras cargan los iconos.
var IconRefreshInterval time.Duration = 250 * time.Millisecond

// RescanDelays son las esperas antes de volver a buscar programas tras un cambio.
// La segunda búsqueda es para lo que Windows tarda más en dar por instalado.
var RescanDelays = []time.Duration{2 * time.Second, 13 * time.Second}
