package main

import (
	"fmt"
	"io"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/source"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("source show", "source", newSourceShowCommand, func(e commandExecution) error {
		return executeSourceShow(e.Command, e.Application, e.Args, e.Stdout, e.Stderr)
	})
}

func newSourceShowCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	command := &cobra.Command{Use: "show"}
	return configureCommand(command, item, handler)
}

func executeSourceShow(command *cobra.Command, application *app.Context, args []string, stdout, stderr io.Writer) error {

	project, err := app.ResolveProject(application.RepoRoot, optionalFlag(command, "project"), application.CWD, false)
	if err != nil {
		return err
	}
	view := *application
	view.RepoRoot = project

	return executeSourceShowDetails(command, &view, args, stdout)
}

func executeSourceShowDetails(command *cobra.Command, application *app.Context, args []string, stdout io.Writer) error {
	project := application.RepoRoot
	query, err := source.ShowRequest(project, args[0], optionalFlag(command, "filter"), optionalFlag(command, "type"))
	if err != nil {
		return err
	}
	items := query.Items
	if query.Selected != nil {
		item := *query.Selected
		if application.Quiet {
			return nil
		}
		typeName := item.Kind
		if item.SourceKind != nil {
			typeName += " (" + *item.SourceKind + ")"
		}
		block := output.ShowBlock{Kind: "source", Identity: item.Name, Fields: []output.ShowField{{Label: "Name", Value: output.ShowValue{Text: item.Name}}, {Label: "Type", Value: output.ShowValue{Text: typeName}}, {Label: "Location", Value: output.ShowValue{Text: sourceLocation(item), Path: true}}, {Label: "Added", Value: output.ShowValue{Text: item.AddedAt}}}}
		if application.Format == "json" {
			extra, err := jsonObject(item)
			if err != nil {
				return err
			}
			return output.RenderSuccess(stdout, "json", output.ShowEnvelope(block, extra))
		}
		for i, entry := range collectionEntries(item) {
			value := fmt.Sprintf("%s (%s, %s) %s  %s", entry.Label, entry.Kind, entry.Verification.Status, entry.URL, entry.Description)
			if entry.Snapshot != nil {
				value += " [snapshot: " + entry.Snapshot.File + "]"
			}
			block.Fields = append(block.Fields, output.ShowField{Label: fmt.Sprintf("Entry %d", i+1), Value: output.ShowValue{Text: value}})
		}
		profile := commandProfile(stdout, application)
		return output.RenderRaw(stdout, "text", output.RenderShow(block, output.DisplayOptions{RepoRoot: project, Hyperlinks: profile.Hyperlinks}))
	}

	if application.Quiet {
		return nil
	}
	if application.Format == "json" {
		objects := make([]map[string]any, 0, len(items))
		for _, item := range items {
			object, err := jsonObject(item)
			if err != nil {
				return err
			}
			object["identity"] = item.Name
			objects = append(objects, object)
		}
		return output.RenderSuccess(stdout, "json", output.JSONCollection("sources", objects))
	}
	view := output.List{Headers: []string{"NAME", "TYPE", "LOCATION"}, Plural: "sources"}
	for _, item := range items {
		row := output.TextCells(item.Name, item.Kind, sourceLocation(item))
		row[2].Path = true
		view.Rows = append(view.Rows, row)
	}
	options := output.ListOptionsFromProfile(commandProfile(stdout, application), boolFlag(command, "no-headers"), boolFlag(command, "no-trunc"))
	options.RepoRoot = project
	return output.RenderRaw(stdout, "text", output.RenderList(view, options))
}

func collectionEntries(item model.Source) []model.SourceCollectionEntry {
	if item.Collection == nil {
		return nil
	}
	return item.Collection.Entries
}
