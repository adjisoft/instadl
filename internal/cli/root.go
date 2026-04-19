package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"instadl/internal/downloader"
	"instadl/internal/instagram"
	"instadl/internal/scrape"
	"instadl/internal/session"
)

type rootOptions struct {
	CookiesPath string
	OutDir      string
	JSON        bool
	Verbose     bool
	BaseURL     string
	AppID       string
}

func NewRootCommand() *cobra.Command {
	opts := &rootOptions{}

	cmd := &cobra.Command{
		Use:   "instadl",
		Short: "Instagram Web scraper and downloader",
	}

	cmd.PersistentFlags().StringVar(&opts.CookiesPath, "cookies", "cookies.txt", "path to Netscape cookie file")
	cmd.PersistentFlags().StringVar(&opts.OutDir, "out", "downloads", "output directory")
	cmd.PersistentFlags().BoolVar(&opts.JSON, "json", false, "print JSON output")
	cmd.PersistentFlags().BoolVar(&opts.Verbose, "verbose", false, "print verbose logs")
	cmd.PersistentFlags().StringVar(&opts.BaseURL, "base-url", instagram.DefaultBaseURL, "Instagram base URL")
	cmd.PersistentFlags().StringVar(&opts.AppID, "app-id", instagram.DefaultAppID, "Instagram web app ID")
	_ = cmd.PersistentFlags().MarkHidden("base-url")
	_ = cmd.PersistentFlags().MarkHidden("app-id")

	cmd.AddCommand(newProfileCommand(opts))
	cmd.AddCommand(newPostsCommand(opts))
	cmd.AddCommand(newStoryCommand(opts))
	cmd.AddCommand(newAllCommand(opts))
	return cmd
}

func newProfileCommand(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "profile <username>",
		Short: "Fetch a user profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withApp(cmd.Context(), opts, func(app *appContext) error {
				username := args[0]
				profile, err := app.client.GetProfile(app.ctx, username)
				if err != nil {
					return err
				}
				profilePath, err := app.downloader.SaveProfile(app.ctx, profile)
				if err != nil {
					return err
				}
				if opts.JSON {
					return printJSON(cmd.OutOrStdout(), profile)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "username: %s\nfollowers: %d\nfollowing: %d\nposts: %d\nsaved: %s\n", profile.Username, profile.FollowersCount, profile.FollowingCount, profile.PostsCount, profilePath)
				return nil
			})
		},
	}
}

func newPostsCommand(opts *rootOptions) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "posts <username>",
		Short: "Download posts for a user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withApp(cmd.Context(), opts, func(app *appContext) error {
				username := args[0]
				posts, err := app.client.ListPosts(app.ctx, username, limit)
				if err != nil {
					return err
				}
				result, err := app.downloader.SavePosts(app.ctx, username, posts)
				if err != nil {
					return err
				}
				if opts.JSON {
					return printJSON(cmd.OutOrStdout(), result)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "target: %s\nposts found: %d\nfiles downloaded: %d\noutput: %s\n", result.Target, result.Found, result.Downloaded, filepath.Join(opts.OutDir, username, "posts"))
				return nil
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 0, "limit number of posts; 0 means all reachable posts")
	return cmd
}

func newStoryCommand(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "story <username>",
		Short: "Download active stories for a user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withApp(cmd.Context(), opts, func(app *appContext) error {
				username := args[0]
				stories, err := app.client.GetStories(app.ctx, username)
				if err != nil {
					return err
				}
				result, err := app.downloader.SaveStories(app.ctx, username, stories)
				if err != nil {
					return err
				}
				if opts.JSON {
					return printJSON(cmd.OutOrStdout(), result)
				}
				fmt.Fprintf(cmd.OutOrStdout(), "target: %s\nstories found: %d\nfiles downloaded: %d\noutput: %s\n", result.Target, result.Found, result.Downloaded, filepath.Join(opts.OutDir, username, "stories"))
				return nil
			})
		},
	}
}

func newAllCommand(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "all <username>",
		Short: "Download profile, posts, and active stories for a user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withApp(cmd.Context(), opts, func(app *appContext) error {
				username := args[0]
				result, err := scrape.NewService(app.client, app.downloader, opts.OutDir).FetchAllUserMediaCLI(app.ctx, username, nil)
				if err != nil {
					return err
				}
				if opts.JSON {
					return printJSON(cmd.OutOrStdout(), result)
				}
				fmt.Fprintf(
					cmd.OutOrStdout(),
					"target: %s\nposts found: %d\nstories found: %d\nmedia downloaded: %d\noutput: %s\n",
					username,
					len(result.Posts),
					len(result.Stories),
					countResultMedia(result),
					result.OutputDir,
				)
				if len(result.Warnings) > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "warnings: %d\n", len(result.Warnings))
				}
				return nil
			})
		},
	}
}

type appContext struct {
	ctx        context.Context
	client     *instagram.Client
	downloader *downloader.Downloader
}

func withApp(parent context.Context, opts *rootOptions, fn func(*appContext) error) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()

	jar, _, err := session.LoadJar(opts.CookiesPath)
	if err != nil {
		return err
	}
	httpClient := session.NewHTTPClient(jar)
	client, err := instagram.NewClient(httpClient, opts.BaseURL, opts.AppID, opts.Verbose)
	if err != nil {
		return err
	}

	app := &appContext{
		ctx:        ctx,
		client:     client,
		downloader: downloader.New(httpClient, opts.OutDir),
	}
	return fn(app)
}

func printJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func countResultMedia(result scrape.ScrapeResult) int {
	total := len(result.Stories)
	for _, post := range result.Posts {
		total += len(post.Media)
	}
	return total
}
