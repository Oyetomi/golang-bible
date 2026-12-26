package httpapi

import (
	"measure/layered/domain"
	"measure/web"
)

func toDetails(in Template) domain.Details {
	return domain.Details{
		Title: in.Title,
		Text:  in.Text,
	}
}

func fromTemplate(t domain.Template) Template {
	d := t.Details()
	return Template{
		ID:    t.ID(),
		Title: d.Title,
		Text:  d.Text,
	}
}

func fromProblems(problems []domain.Problem) []web.Field {
	fields := make([]web.Field, len(problems))
	for i, p := range problems {
		fields[i] = web.Field{Field: p.Field, Message: p.Message}
	}
	return fields
}
