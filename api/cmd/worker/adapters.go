package main

import (
	_ "time/tzdata"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/escribe"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/granicus"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/legistar"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/primegov"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/rctc"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/vctc"
)

var adapters = map[string]sources.Constructor{
	"la-metro":  legistar.Constructor(legistar.LAMetro),
	"lossan":    legistar.Constructor(legistar.LOSSAN),
	"metrolink": granicus.Constructor(granicus.Metrolink),
	"octa":      legistar.Constructor(legistar.OCTA),
	"rctc":      rctc.Constructor(rctc.RCTC),
	"sandag":    escribe.Constructor(escribe.SANDAG),
	"sbcta":     primegov.Constructor(primegov.SBCTA),
	"vctc":      vctc.Constructor(vctc.VCTC),
}
