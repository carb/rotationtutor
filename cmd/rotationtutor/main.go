package main

import (
	"flag"
	"strconv"

	"rotationtutor/internal/coaches"
	"rotationtutor/internal/combatlog"
	"rotationtutor/internal/effects"
	"rotationtutor/internal/forever"
	"rotationtutor/internal/tutor"
	"rotationtutor/internal/wcl"
	"rotationtutor/internal/web"

	"go.uber.org/fx"
)

func main() {
	port := flag.Int("port", 8765, "local HTTP port")
	flag.Parse()
	fx.New(
		fx.Supply(web.Config{Port: strconv.Itoa(*port)}),
		fx.Provide(
			combatlog.NewReader,
			fx.Annotate(forever.NewEngine, fx.As(new(tutor.Simulator))),
			fx.Annotate(tutor.NewService, fx.ParamTags("", "", `group:"tutors"`)),
			fx.Annotate(coaches.DPS, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(coaches.Rotation, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(coaches.Cooldowns, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(coaches.Execution, fx.ResultTags(`group:"tutors"`)),
			fx.Annotate(forever.NewCatalog, fx.As(fx.Self()), fx.As(new(effects.Durations))),
			fx.Annotate(wcl.NewClient, fx.As(new(web.Importer))),
			web.NewHandler,
		),
		fx.Invoke(web.Run),
	).Run()
}
