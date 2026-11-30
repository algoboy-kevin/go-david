package main

import (
	"fmt"

	"github.com/algoboy-kevin/go-david/internal/model"
	"github.com/algoboy-kevin/go-david/internal/output"
	"github.com/algoboy-kevin/go-david/internal/schema"
	"github.com/algoboy-kevin/go-david/internal/source"
	"github.com/algoboy-kevin/go-david/internal/validate"
	"github.com/algoboy-kevin/go-david/internal/yamlio"
)

// loadItems turns the workspace's file list into the decoded model values the
// pure formatters take. Every kind is decoded with the strict yamlio loader;
// problems carry the file path and never stop the pass. It is shared by the
// read verbs (list, show) so one loader decides what an item file is.
//
// PRD.md is skipped on purpose: it is a document without an ID (PRD section 6),
// so no list line and no show ref can address it yet.
func loadItems(src source.Source) (output.Items, model.Problems) {
	var items output.Items
	var probs model.Problems
	paths, err := src.List()
	if err != nil {
		probs.Add(".", "", fmt.Sprintf("list workspace: %v", err), "check the workspace is readable")
		return items, probs
	}
	for _, p := range paths {
		kind, known := validate.KindFor(p)
		if !known || kind == schema.KindConfig || kind == schema.KindPRD {
			continue
		}
		data, err := src.Read(p)
		if err != nil {
			probs.Add(p, "", fmt.Sprintf("cannot read %s: %v", p, err), "pass a path that exists inside the workspace")
			continue
		}
		var target any
		switch kind {
		case schema.KindRequirement:
			target = &model.Requirement{}
		case schema.KindFeature:
			target = &model.Feature{}
		case schema.KindSpec:
			target = &model.Spec{}
		case schema.KindReview:
			target = &model.ReviewItem{}
		case schema.KindDocument:
			target = &model.Document{}
		default:
			continue
		}
		doc, found := yamlio.Load(data, target)
		for _, problem := range found {
			problem.Path = p
			probs = append(probs, problem)
		}
		if doc.HasFront {
			switch v := target.(type) {
			case *model.Requirement:
				v.Body = doc.Body
			case *model.Feature:
				v.Body = doc.Body
			case *model.Spec:
				v.Body = doc.Body
			case *model.ReviewItem:
				v.Body = doc.Body
			case *model.Document:
				v.Body = doc.Body
			}
		}
		switch v := target.(type) {
		case *model.Requirement:
			items.Requirements = append(items.Requirements, *v)
		case *model.Feature:
			items.Features = append(items.Features, *v)
		case *model.Spec:
			items.Specs = append(items.Specs, *v)
		case *model.ReviewItem:
			items.Reviews = append(items.Reviews, *v)
		case *model.Document:
			items.Documents = append(items.Documents, *v)
		}
	}
	return items, probs
}
