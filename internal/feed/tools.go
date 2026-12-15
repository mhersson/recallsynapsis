package feed

import (
	"context"

	"github.com/mhersson/recallsynapsis/internal/module"
)

// tools are the module's MCP tools. Their descriptions carry all the guidance
// a client gets, since a gateway such as Portal relays neither annotations
// nor instructions.
func (f feed) tools() []module.Tool {
	return []module.Tool{
		module.NewTool("create_feed_post", "Publish a story to the owner's private feed: what a publication reported, "+
			"and apart from it what it suggests for one of the owner's projects or for a new one. "+
			"Only the API token the owner made the feed's writer may call it. "+
			"key is the publication's stable key. A call whose key, or, with no predecessor, whose url the feed has already "+
			"gives that story with created false and changes nothing, so a call may be sent again. "+
			"url is the canonical source and sources the other reports, each an http or https address; "+
			"tracking arguments are dropped and a YouTube video is kept as its watch page. "+
			"headline and summary say what was reported, and proposal alone what you suggest: "+
			"area is the project's slug or name, left out for a new project, with feature, rationale and an experiment. "+
			"media is a link with its alt text, or an image already on this server, by its path under /api/. "+
			"A substantial update is a new story with its own key that gives the old one's story_id as predecessor; the old one stays as it is.",
			module.Write, f.create),
		module.NewTool("list_feed_posts", "List the owner's feed, 20 stories a page unless limit says up to 50. "+
			"order is latest, the newest published first, when left out; for_you, the owner's ranking: recency first, "+
			"a story for one of their projects a day ahead, then at most a day either way from their repeated votes on its topics and its source, "+
			"two days for a source they prefer, none of a source they mute, room for stories of something new and no run of one source; "+
			"or saved, the stories they bookmarked, the most recently first. "+
			"area keeps it to one project, by its slug or name, or to the stories that propose a new project with personal; "+
			"from and to keep it to days published, YYYY-MM-DD; query to stories that hold its words. "+
			"next is what to give as before, with the same order, for the next page, and empty at the last; "+
			"a page of for_you goes on in the ranking its first page made, and a first page ranks again. "+
			"counts are how many stories the owner saved, voted up and voted down. Each story gives the owner's own vote and bookmark.",
			module.Read, f.list),
		module.NewTool("get_feed_post", "Read one story of the owner's feed in full by its story_id: "+
			"its facts and sources, its proposal and the project it is for, its discussion in order, and what links to it.",
			module.Read, f.getPost),
		module.NewTool("list_feed_feedback", "Read the owner's feedback on their feed, to learn what they want of it: "+
			"the stories they most recently voted on or saved, the latest first, 20 unless limit says up to 50, "+
			"each with its source, its topics, the project it proposes for and their vote and bookmark; "+
			"preferences, what the for_you order weighs now: the topics and the sources they voted on most, "+
			"each with its net votes and its weight in days, and each source they prefer or mute; "+
			"and how many stories are saved, voted up and voted down. A bookmark is no vote. "+
			"It changes nothing: only the owner votes, saves and sets preferences, in the web app.",
			module.Read, f.review),
	}
}

type getIn struct {
	StoryID string `json:"story_id" jsonschema:"the story's id, a decimal such as 42, as a string"`
}

func (f feed) getPost(ctx context.Context, in getIn) (detail, error) {
	id, err := parseID("story_id", in.StoryID)
	if err != nil {
		return detail{}, err
	}

	return f.read(ctx, id)
}
