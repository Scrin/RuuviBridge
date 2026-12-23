package main

import (
	"flag"
	"os"

	"github.com/rs/zerolog/log"

	"github.com/barcar/RuuviBridge/common/logging"
	"github.com/barcar/RuuviBridge/common/version"
	"github.com/barcar/RuuviBridge/config"
	"github.com/barcar/RuuviBridge/processor"
)

func main() {
	run(os.Args[1:], processor.Run)
}

func run(args []string, runProcessor func(config.Config)) {
	flags := flag.NewFlagSet("ruuvibridge", flag.ContinueOnError)
	configPath := flags.String("config", "./config.yml", "The path to the configuration")
	strictConfig := flags.Bool("strict-config", false, "Use strict parsing for the config file; will throw errors for invalid fields")
	versionFlag := flags.Bool("version", false, "Prints the version and exits")
	if err := flags.Parse(args); err != nil {
		log.Fatal().Err(err).Msg("Failed to parse command line arguments")
	}
	if *versionFlag {
		version.Print()
		return
	}

	conf, err := config.ReadConfig(*configPath, *strictConfig)
	logging.Setup(conf.Logging) // logging should be set up with logging config before logging a possible error in the config, weird, I know
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load config")
	}
	log.Debug().Str("configfile", *configPath).Msg("Config loaded")
	runProcessor(conf)
}
