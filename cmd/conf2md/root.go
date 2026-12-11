package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/subosito/gotenv"

	"github.com/c4rth/conf2md/internal/config"
	"github.com/c4rth/conf2md/internal/confluence"
	"github.com/c4rth/conf2md/internal/exporter"
)

func initConfig(settings *viper.Viper, logger *zerolog.Logger) error {
	if err := gotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Warn().Err(err).Msg("continuing without .env file")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	settings.AddConfigPath(cwd)
	settings.SetConfigName("config")
	settings.SetEnvPrefix("CONF2MD")
	settings.SetEnvKeyReplacer(strings.NewReplacer(".", "__", "-", "_"))
	settings.AutomaticEnv()

	if err := settings.ReadInConfig(); err != nil {
		if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); !ok {
			return fmt.Errorf("read configuration: %w", err)
		}
	} else {
		logger.Info().Msgf("using config file: %s", settings.ConfigFileUsed())
	}
	return nil
}

func resolveArgs(settings *viper.Viper) config.CmdLineArgs {
	return config.CmdLineArgs{
		Space:          settings.GetString("space"),
		Page:           settings.GetString("page"),
		OutputDir:      settings.GetString("output"),
		ConfluenceURL:  strings.TrimRight(settings.GetString("url"), "/"),
		ConfluenceAPI:  settings.GetString("api"),
		Token:          settings.GetString("token"),
		ExportChildren: settings.GetBool("children"),
		Local:          settings.GetBool("local"),
		Markdown:       strings.ToLower(strings.TrimSpace(settings.GetString("markdown"))),
		LogLevel:       settings.GetString("log-level"),
		DumpJSON:       settings.GetBool("dump-json"),
		Timeout:        settings.GetDuration("timeout"),
		Concurrency:    settings.GetInt("concurrency"),
	}
}

func newRootCommand(logger *zerolog.Logger) *cobra.Command {
	var args config.CmdLineArgs
	settings := viper.New()

	command := &cobra.Command{
		Use:   "conf2md",
		Short: "Convert Confluence content to Markdown",
		Args: func(cmd *cobra.Command, args []string) error {
			return asUsageError(cobra.NoArgs(cmd, args))
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			if err := initConfig(settings, logger); err != nil {
				return err
			}
			args = resolveArgs(settings)
			level, err := zerolog.ParseLevel(args.LogLevel)
			if err != nil {
				return asUsageError(fmt.Errorf("invalid log level %q: %w", args.LogLevel, err))
			}
			*logger = logger.Level(level)
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := args.Validate(); err != nil {
				return asUsageError(err)
			}

			options := exporter.ExportOptions{
				Page:           args.Page,
				Space:          args.Space,
				OutputDir:      args.OutputDir,
				Markdown:       args.Markdown,
				DumpJSON:       args.DumpJSON,
				ExportChildren: args.ExportChildren,
				Local:          args.Local,
				Concurrency:    args.Concurrency,
				Logger:         *logger,
			}
			var source exporter.PageSource
			if !options.Local {
				pageSource, err := confluence.NewSource(confluence.APIOptions{
					BaseURL:     args.ConfluenceURL,
					APIPath:     args.ConfluenceAPI,
					Token:       args.Token,
					Timeout:     args.Timeout,
					Concurrency: args.Concurrency,
					Logger:      *logger,
				})
				if err != nil {
					return fmt.Errorf("creating Confluence source: %w", err)
				}
				source = pageSource
			}
			return exporter.ConvertConfluenceToMarkdown(cmd.Context(), options, source)
		},
	}
	command.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return asUsageError(err)
	})
	command.Version = version
	command.SetVersionTemplate(fmt.Sprintf("conf2md {{.Version}} (commit %s, built %s)\n", commit, date))
	command.InitDefaultCompletionCmd()
	command.Flags().StringVarP(&args.Space, "space", "s", "", "Confluence space key (env: CONF2MD_SPACE)")
	command.Flags().StringVarP(&args.Page, "page", "p", "", "Confluence page ID/title ('+' for spaces) or file path (env: CONF2MD_PAGE)")
	command.Flags().StringVarP(&args.OutputDir, "output", "o", "output", "Directory to save Markdown files (env: CONF2MD_OUTPUT)")
	command.Flags().StringVarP(&args.ConfluenceURL, "url", "u", "", "Confluence base URL (env: CONF2MD_URL)")
	command.Flags().StringVarP(&args.ConfluenceAPI, "api", "a", "/rest/api", "Confluence API endpoint (env: CONF2MD_API)")
	command.Flags().StringVarP(&args.Token, "token", "t", "", "Confluence API token (env: CONF2MD_TOKEN)")
	command.Flags().BoolVarP(&args.ExportChildren, "children", "c", true, "export child pages (env: CONF2MD_CHILDREN)")
	command.Flags().BoolVarP(&args.Local, "local", "l", false, "use local mode (env: CONF2MD_LOCAL)")
	command.Flags().StringVarP(&args.Markdown, "markdown", "m", config.MarkdownPymdownx, "Markdown flavor: pymdownx or gfm (env: CONF2MD_MARKDOWN)")
	command.Flags().StringVar(&args.LogLevel, "log-level", "info", "logging level: trace, debug, info, warn, error, fatal, panic, or disabled (env: CONF2MD_LOG_LEVEL)")
	command.Flags().BoolVar(&args.DumpJSON, "dump-json", false, "write raw page JSON files (env: CONF2MD_DUMP_JSON)")
	command.Flags().DurationVar(&args.Timeout, "timeout", confluence.DefaultTimeout, "maximum duration of each Confluence HTTP request, 0 disables it (env: CONF2MD_TIMEOUT)")
	command.Flags().IntVar(&args.Concurrency, "concurrency", 4, "maximum number of pages crawled in parallel, and of attachments downloaded in parallel per page (env: CONF2MD_CONCURRENCY)")
	cobra.CheckErr(settings.BindPFlags(command.Flags()))
	return command
}
