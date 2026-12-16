package forge

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Work items van Azure Boards als issues. Ze horen bij een project, niet bij een repository: de lijst is dus die van het
// hele project.

// azureOpenQuery zijn de work items van het project die niet in een gebruikelijke eindstatus staan. WIQL kan niet op de
// categorie van een status filteren; een eigen eindstatus met een andere naam telt daarom als open.
const azureOpenQuery = "SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project " +
	"AND [System.State] NOT IN ('Closed', 'Done', 'Completed', 'Removed') ORDER BY [System.ChangedDate] DESC"

var azureClosedStates = []string{"Closed", "Done", "Completed", "Removed"}

// azureIssueTypes is welk soort work item een nieuwe issue wordt: het eerste dat het project kent. "Task" zit in elk
// standaardproces.
var azureIssueTypes = []string{"Issue", "Bug", "Task"}

var (
	azureBreaks = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li|h[1-6]|tr)>`)
	azureTags   = regexp.MustCompile(`<[^>]*>`)
)

type azureWorkItem struct {
	ID     int `json:"id"`
	Fields struct {
		Project     string       `json:"System.TeamProject"`
		Type        string       `json:"System.WorkItemType"`
		Title       string       `json:"System.Title"`
		State       string       `json:"System.State"`
		Description string       `json:"System.Description"`
		ReproSteps  string       `json:"Microsoft.VSTS.TCM.ReproSteps"`
		Author      azurePerson  `json:"System.CreatedBy"`
		Assigned    *azurePerson `json:"System.AssignedTo"`
		Comments    int          `json:"System.CommentCount"`
		Changed     time.Time    `json:"System.ChangedDate"`
	} `json:"fields"`
}

// plainText maakt van de HTML van een veld leesbare tekst.
func plainText(content string) string {
	content = azureTags.ReplaceAllString(azureBreaks.ReplaceAllString(content, "\n"), "")

	return strings.TrimSpace(strings.ReplaceAll(html.UnescapeString(content), " ", " "))
}

func (a *AzureAdapter) workItemPage(id int) string {
	return a.API + "/" + url.PathEscape(a.Project) + "/_workitems/edit/" + strconv.Itoa(id)
}

func (a *AzureAdapter) workItemURL(id int) string {
	return a.API + "/_apis/wit/workitems/" + strconv.Itoa(id) + "?api-version=" + azureVersion
}

func (a *AzureAdapter) issue(item azureWorkItem) Issue {
	state := IssueOpen
	if slices.Contains(azureClosedStates, item.Fields.State) {
		state = IssueClosed
	}
	body := item.Fields.Description
	if body == "" {
		// Een bug heeft zijn tekst bij de stappen om hem na te doen.
		body = item.Fields.ReproSteps
	}

	issue := Issue{
		Number: item.ID, URL: a.workItemPage(item.ID), Title: item.Fields.Title, Body: plainText(body), State: state,
		Author: item.Fields.Author.Name,
	}
	if item.Fields.Assigned != nil {
		issue.Assignees = []string{item.Fields.Assigned.Name}
	}

	return issue
}

func (a *AzureAdapter) readWorkItem(ctx context.Context, id int) (azureWorkItem, error) {
	var item azureWorkItem
	err := a.Client.getJSON(optionalScope(ctx), a.workItemURL(id), nil, &item)

	return item, err
}

// own: het work item is van het project van de repository.
func (a *AzureAdapter) own(item azureWorkItem) bool {
	return strings.EqualFold(item.Fields.Project, a.Project)
}

// ReadIssue leest een work item. De nummers gelden voor de hele organisatie: dat van een ander project is er hier niet.
func (a *AzureAdapter) ReadIssue(ctx context.Context, number int) (Issue, bool, error) {
	item, err := a.readWorkItem(ctx, number)
	if err != nil {
		return orMissing(err, Issue{})
	}
	if !a.own(item) {
		return Issue{}, false, nil
	}

	return a.issue(item), true, nil
}

// ListIssues geeft hoogstens limit open work items, de laatst gewijzigde eerst.
func (a *AzureAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	issues, _, err := a.ListIssuesAt(ctx, 0, limit)

	return issues, err
}

// ListIssuesAt geeft hoogstens limit open work items na de eerste offset, en of er meer volgen. Zonder het recht op work
// items zijn er geen: een weigering als fout zou de app ook de pull requests een tijd niet meer laten vragen.
func (a *AzureAdapter) ListIssuesAt(ctx context.Context, offset, limit int) ([]IssueSummary, bool, error) {
	ctx = optionalScope(ctx)
	query := a.API + "/" + url.PathEscape(a.Project) + "/_apis/wit/wiql?$top=" + strconv.Itoa(MaxListPages*listPageSize) +
		"&api-version=" + azureVersion
	var found struct {
		Items []struct {
			ID int `json:"id"`
		} `json:"workItems"`
	}
	if err := a.Client.postJSON(ctx, query, nil, map[string]string{"query": azureOpenQuery}, &found); err != nil {
		if errors.Is(err, ErrNoAccess) {
			return nil, false, nil
		}

		return nil, false, err
	}

	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]azureWorkItem, error) {
		first := min((page-1)*listPageSize, len(found.Items))
		ids := make([]string, 0, listPageSize)
		for _, item := range found.Items[first:min(first+listPageSize, len(found.Items))] {
			ids = append(ids, strconv.Itoa(item.ID))
		}
		if len(ids) == 0 {
			return nil, nil
		}

		var reply struct {
			Value []azureWorkItem `json:"value"`
		}
		target := a.API + "/_apis/wit/workitems?ids=" + strings.Join(ids, ",") + "&api-version=" + azureVersion
		err := a.Client.getJSON(ctx, target, nil, &reply)

		return reply.Value, err
	}, func(item azureWorkItem) (IssueSummary, bool) {
		summary := IssueSummary{
			Number: item.ID, URL: a.workItemPage(item.ID), Title: item.Fields.Title, Author: item.Fields.Author.Name,
			Comments: item.Fields.Comments, Updated: item.Fields.Changed,
		}
		if item.Fields.Assigned != nil {
			summary.Assignees = []string{item.Fields.Assigned.Name}
		}

		return summary, true
	})
}

// azurePatch is een wijziging van één veld van een work item.
type azurePatch struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value string `json:"value"`
}

func azureField(name, value string) azurePatch {
	return azurePatch{Op: "add", Path: "/fields/" + name, Value: value}
}

func azureHTML(text string) string {
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
}

var azurePatchHeader = http.Header{"Content-Type": {"application/json-patch+json"}}

// CreateIssue maakt een work item in het project.
func (a *AzureAdapter) CreateIssue(ctx context.Context, req IssueRequest) (Issue, error) {
	ctx = optionalScope(ctx)
	project := a.API + "/" + url.PathEscape(a.Project) + "/_apis/wit"
	var types struct {
		Value []struct {
			Name string `json:"name"`
		} `json:"value"`
	}
	if err := a.Client.getJSON(ctx, project+"/workitemtypes?api-version="+azureVersion, nil, &types); err != nil {
		return Issue{}, err
	}
	kind := ""
	for _, name := range azureIssueTypes {
		for _, known := range types.Value {
			if kind == "" && known.Name == name {
				kind = name
			}
		}
	}
	if kind == "" {
		return Issue{}, &RejectedError{Status: http.StatusBadRequest, Message: "The project has no Issue, Bug or Task work item type."}
	}

	fields := []azurePatch{azureField("System.Title", req.Title)}
	if req.Body != "" {
		field := "System.Description"
		if kind == "Bug" {
			field = "Microsoft.VSTS.TCM.ReproSteps"
		}
		fields = append(fields, azureField(field, azureHTML(req.Body)))
	}
	if req.Assignee != "" {
		fields = append(fields, azureField("System.AssignedTo", a.assignee(ctx, req.Assignee)))
	}

	var item azureWorkItem
	target := project + "/workitems/$" + url.PathEscape(kind) + "?api-version=" + azureVersion
	if err := a.Client.postJSON(ctx, target, azurePatchHeader, fields, &item); err != nil {
		return Issue{}, err
	}

	return a.issue(item), nil
}

// assignee is hoe Azure DevOps de gebruiker van het token kent bij een toewijzing: de naam van zijn account, die uniek
// is. Geeft Azure die niet, dan de weergavenaam name; is die dubbel, dan weigert Azure het work item.
func (a *AzureAdapter) assignee(ctx context.Context, name string) string {
	user, err := a.connectedUser(ctx)
	if err != nil || user.Properties.Account.Value == "" {
		return name
	}

	return user.Properties.Account.Value
}

// CloseIssue zet een work item in de eindstatus van zijn soort, met de reactie in dezelfde wijziging. Alleen een work
// item van dit project.
func (a *AzureAdapter) CloseIssue(ctx context.Context, number int, comment string) (Issue, error) {
	ctx = optionalScope(ctx)
	item, err := a.readWorkItem(ctx, number)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return Issue{}, &RejectedError{Status: http.StatusNotFound, Message: "Azure DevOps does not know this work item."}
		}

		return Issue{}, err
	}
	if !a.own(item) {
		return Issue{}, &RejectedError{
			Status:  http.StatusNotFound,
			Message: "This work item belongs to the project " + item.Fields.Project + ", not to " + a.Project + ".",
		}
	}

	var states struct {
		Value []struct {
			Name     string `json:"name"`
			Category string `json:"category"`
		} `json:"value"`
	}
	target := a.API + "/" + url.PathEscape(a.Project) + "/_apis/wit/workitemtypes/" + url.PathEscape(item.Fields.Type) +
		"/states?api-version=" + azureVersion
	if err := a.Client.getJSON(ctx, target, nil, &states); err != nil {
		return Issue{}, err
	}
	closed := ""
	for _, state := range states.Value {
		if state.Category == "Completed" {
			closed = state.Name
		}
	}
	if closed == "" {
		return Issue{}, &RejectedError{Status: http.StatusBadRequest, Message: "This work item type has no completed state."}
	}

	fields := []azurePatch{azureField("System.State", closed)}
	if comment != "" {
		fields = append(fields, azureField("System.History", azureHTML(comment)))
	}
	var reply azureWorkItem
	if err := a.Client.sendJSON(ctx, http.MethodPatch, a.workItemURL(number), azurePatchHeader, fields, &reply); err != nil {
		return Issue{}, err
	}

	return a.issue(reply), nil
}
