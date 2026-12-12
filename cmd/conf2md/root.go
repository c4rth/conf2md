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
	"github.com/c4rth/conf2md/internal/flavor"
)

func initConfig(v *viper.Viper, logger *zerolog.Logger) error {
	if err := gotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Warn().Err(err).Msg("continuing without .env file")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	v.AddConfigPath(cwd)
	v.SetConfigName("config")
	v.SetEnvPrefix("CONF2MD")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "__", "-", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); !ok {
			return fmt.Errorf("read configuration: %w", err)
		}
	} else {
		logger.Info().Str("file", v.ConfigFileUsed()).Msg("using config file")
	}
	return nil
}

// resolveSettings reads every option from Viper, which layers flags over
// environment variables, the config file, and the flag defaults.
func resolveSettings(v *viper.Viper) config.Settings {
	return config.Settings{
		URL:           v.GetString("url"),
		Cloud:         v.GetString("cloud"),
		OutputDir:     v.GetString("output"),
		ConfluenceAPI: v.GetString("api"),
		Token:         v.GetString("token"),
		Recursive:     v.GetBool("recursive"),
		Markdown:      strings.ToLower(strings.TrimSpace(v.GetString("markdown"))),
		LogLevel:      v.GetString("log-level"),
		DumpJSON:      v.GetBool("dump-json"),
		Timeout:       v.GetDuration("timeout"),
		Concurrency:   v.GetInt("concurrency"),
	}
}

func showHelpForUsageError(cmd *cobra.Command, err error) error {
	if _, ok := errors.AsType[*usageError](err); !ok {
		return err
	}
	if helpErr := cmd.Help(); helpErr != nil {
		return errors.Join(err, fmt.Errorf("display help: %w", helpErr))
	}
	return err
}

func newRootCommand(logger *zerolog.Logger) *cobra.Command {
	var settings config.Settings
	var helpOnly bool
	v := viper.New()

	command := &cobra.Command{
		Use:   "conf2md",
		Short: "Convert Confluence content to Markdown",
		Args: func(cmd *cobra.Command, args []string) error {
			return showHelpForUsageError(cmd, asUsageError(cobra.NoArgs(cmd, args)))
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				helpOnly = true
				return cmd.Help()
			}
			if err := initConfig(v, logger); err != nil {
				return err
			}
			settings = resolveSettings(v)
			level, err := zerolog.ParseLevel(settings.LogLevel)
			if err != nil {
				return showHelpForUsageError(cmd, asUsageError(fmt.Errorf("parse log level %q: %w", settings.LogLevel, err)))
			}
			*logger = logger.Level(level)
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if helpOnly {
				return nil
			}
			target, err := settings.ResolveTarget()
			if err != nil {
				return showHelpForUsageError(cmd, asUsageError(err))
			}

			options := exporter.ExportOptions{
				Page:        target.Page,
				Space:       target.Space,
				OutputDir:   settings.OutputDir,
				Markdown:    settings.Markdown,
				DumpJSON:    settings.DumpJSON,
				Recursive:   settings.Recursive,
				Local:       target.Local,
				Concurrency: settings.Concurrency,
				Logger:      *logger,
			}
			var source exporter.PageSource
			if !target.Local {
				pageSource, err := confluence.NewSource(confluence.APIOptions{
					BaseURL:     target.BaseURL,
					APIPath:     settings.ConfluenceAPI,
					Token:       settings.Token,
					Timeout:     settings.Timeout,
					Concurrency: settings.Concurrency,
					Logger:      *logger,
				})
				if err != nil {
					return fmt.Errorf("create Confluence source: %w", err)
				}
				source = pageSource
			}
			return exporter.ConvertConfluenceToMarkdown(cmd.Context(), options, source)
		},
	}
	command.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return showHelpForUsageError(command, asUsageError(err))
	})
	command.Version = version
	command.SetVersionTemplate(fmt.Sprintf("conf2md {{.Version}} (commit %s, built %s)\n", commit, date))
	command.InitDefaultCompletionCmd()
	flags := command.Flags()
	flags.StringP("url", "u", "", "Confluence page URL (/spaces/<space>/pages/<id>) or local file path (env: CONF2MD_URL)")
	flags.StringP("cloud", "c", "", "Confluence Cloud API endpoint (env: CONF2MD_CLOUD)")
	flags.StringP("output", "o", "output", "Directory to save Markdown files (env: CONF2MD_OUTPUT)")
	flags.StringP("api", "a", "/rest/api", "Confluence API endpoint (env: CONF2MD_API)")
	flags.StringP("token", "t", "", "Confluence API token (env: CONF2MD_TOKEN)")
	flags.BoolP("recursive", "r", true, "export child pages recursively (env: CONF2MD_RECURSIVE)")
	flags.StringP("markdown", "m", flavor.MarkdownPymdownx, "Markdown flavor: pymdownx or gfm (env: CONF2MD_MARKDOWN)")
	flags.String("log-level", "info", "logging level: trace, debug, info, warn, error, fatal, panic, or disabled (env: CONF2MD_LOG_LEVEL)")
	flags.Bool("dump-json", false, "write raw page JSON files (env: CONF2MD_DUMP_JSON)")
	flags.Duration("timeout", confluence.DefaultTimeout, "maximum duration of each Confluence HTTP request, 0 disables it (env: CONF2MD_TIMEOUT)")
	flags.Int("concurrency", 4, "maximum number of pages crawled in parallel, and of attachments downloaded in parallel per page (env: CONF2MD_CONCURRENCY)")
	cobra.CheckErr(v.BindPFlags(flags))
	return command
}
