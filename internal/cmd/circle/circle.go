// Package circle manages circles, members and invitations.
package circle

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/models"
)

// NewCommand builds "teanode circle", the named sets of people on this
// server who know each other, and the invitations to join one.
//
// A circle is named by its identifier, which "circle list" prints. People are
// named by username, the way "teanode user" names accounts.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "circle",
		Usage: "the circles you are in: family, friends or colleagues on this server",
		Commands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "list your circles",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runCircleList,
			},
			{
				Name:      "show",
				Usage:     "show a circle: its members and, for an admin, the invitations still waiting",
				ArgsUsage: "<circle-id>",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runCircleShow,
			},
			{
				Name:      "create",
				Usage:     "make a circle, with you as its admin",
				ArgsUsage: "<name>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "kind", Usage: "what it is for: family, friends or colleagues", Required: true},
					cmd.JSONFlag(),
				},
				Action: runCircleCreate,
			},
			{
				Name:      "rename",
				Usage:     "change a circle's name; needs an admin",
				ArgsUsage: "<circle-id> <name>",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runCircleRename,
			},
			{
				Name:      "delete",
				Usage:     "delete a circle with its members, invitations, calendar, albums, chat and address book; needs an admin",
				ArgsUsage: "<circle-id>",
				Flags:     []cli.Flag{cmd.ForceFlag()},
				Action:    runCircleDelete,
			},
			{
				Name:      "invite",
				Usage:     "invite somebody by username; needs an admin",
				ArgsUsage: "<circle-id> <username>",
				Description: "The answer is the same whether or not the username is an account, so this is\n" +
					"not a way to list who is on the server. The person is told, and joins when\n" +
					"they accept.",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "admin", Usage: "invite them as an admin rather than a member"},
				},
				Action: runCircleInvite,
			},
			{
				Name:   "invitations",
				Usage:  "list the invitations to you that you have not answered",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runCircleInvitations,
			},
			{
				Name:      "accept",
				Usage:     "join a circle you were invited to",
				ArgsUsage: "<invitation-id>",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runCircleAccept,
			},
			{
				Name:      "decline",
				Usage:     "turn down an invitation",
				ArgsUsage: "<invitation-id>",
				Action:    runCircleDecline,
			},
			{
				Name:      "withdraw",
				Usage:     "take back an invitation nobody has answered; needs an admin",
				ArgsUsage: "<invitation-id>",
				Action:    runCircleWithdraw,
			},
			{
				Name:      "role",
				Usage:     "make a member an admin, or an admin a member; needs an admin",
				ArgsUsage: "<circle-id> <username> admin|member",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runCircleRole,
			},
			{
				Name:      "remove",
				Usage:     "take a member out of a circle; needs an admin",
				ArgsUsage: "<circle-id> <username>",
				Flags:     []cli.Flag{cmd.ForceFlag()},
				Action:    runCircleRemove,
			},
			{
				Name:      "leave",
				Usage:     "leave a circle",
				ArgsUsage: "<circle-id>",
				Flags:     []cli.Flag{cmd.ForceFlag()},
				Action:    runCircleLeave,
			},
			{
				Name:   "people",
				Usage:  "list everybody you share a circle with, once each",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runCirclePeople,
			},
			{
				Name:      "person",
				Usage:     "show a person's card: who they are to you and a few items of everything of theirs you can see",
				ArgsUsage: "<username|user-id>",
				Description: "Somebody you share a circle with, by username or account id, or one of your own\n" +
					"contacts with --contact. The card holds your contact details for them, the circles\n" +
					"you share and a few items from each part of the app that concerns them: where they\n" +
					"are and their visits today, the health they share, photos of them and albums they\n" +
					"shared, recent mail with them, recordings they speak in, and memory pages about\n" +
					"them. A part says why it shows nothing: they have not shared it, or no contact of\n" +
					"yours is linked to them. Somebody you share no circle with is not found.",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "contact", Usage: "one of your contacts instead of a username, <address-book-id>/<contact-id>"},
					&cli.IntFlag{Name: "limit", Usage: "how many items to show of each part, 3 by default, at most 10"},
					cmd.JSONFlag(),
				},
				Action: runCirclePerson,
			},
			{
				Name:      "relate",
				Usage:     "say what somebody you share a circle with is to you: father, wife, friend",
				ArgsUsage: "<username> <relationship>",
				Description: "The other person is told, and sees you as the opposite (a father sees a son or\n" +
					"daughter, worded by how you are described: teanode user update --pronoun).\n" +
					"It is one fact between the two of you: saying it again changes it for both.\n" +
					"Only the two of you see it, and your agent knows it, so \"my father\" means\n" +
					"that person.\n\n" +
					"The relationships are:\n" + relationshipTermsHelp(),
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runCircleRelate,
			},
			{
				Name:        "unrelate",
				Usage:       "take away what you and somebody are to each other, whichever of you said it",
				ArgsUsage:   "<username>",
				Description: "The other person is told.",
				Flags:       []cli.Flag{cmd.JSONFlag()},
				Action:      runCircleUnrelate,
			},
			{
				Name:      "add",
				Usage:     "put an account in a circle without an invitation; needs user:manage",
				ArgsUsage: "<circle-id> <username>",
				Description: "For an account made for somebody who will not set it up themselves. The\n" +
					"circle does not have to be one you are in.",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "admin", Usage: "add them as an admin rather than a member"},
					cmd.JSONFlag(),
				},
				Action: runCircleAdd,
			},
		},
	}
}

// circleMemberRole is the role --admin asks for.
func circleMemberRole(command *cli.Command) string {
	if command.Bool("admin") {
		return "admin"
	}
	return "member"
}

func runCircleList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circles, err := client.ListCircles(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circles)
	}
	if len(circles) == 0 {
		fmt.Println("you are not in any circle; make one with: teanode circle create --kind family <name>")
		return nil
	}
	rows := make([][]string, 0, len(circles))
	for _, circle := range circles {
		rows = append(rows, []string{circle.ID, cmd.ForTerminal(circle.Name), circle.CircleKind, circle.MemberRole, fmt.Sprint(len(circle.Members))})
	}
	return cmd.PrintTable([]string{"ID", "NAME", "KIND", "YOU ARE", "MEMBERS"}, rows)
}

func runCircleShow(ctx context.Context, command *cli.Command) error {
	circleId := command.Args().First()
	if circleId == "" {
		return cmd.Usage("which circle? usage: teanode circle show <circle-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circle, err := client.ReadCircle(ctx, connection, circleId)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+circleId)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circle)
	}
	fmt.Printf("%s, created %s; you are %s\n\n", cmd.CircleDescription(circle), circle.CreatedAt.Format("2006-01-02"), circle.MemberRole)
	rows := make([][]string, 0, len(circle.Members))
	for _, member := range circle.Members {
		rows = append(rows, []string{cmd.ForTerminal(member.Username), cmd.ForTerminal(member.Name), member.MemberRole, member.JoinedAt.Format("2006-01-02")})
	}
	if err := cmd.PrintTable([]string{"USERNAME", "NAME", "ROLE", "JOINED"}, rows); err != nil {
		return err
	}
	if len(circle.PendingInvitations) > 0 {
		fmt.Println("\nWaiting for an answer:")
		rows = rows[:0]
		for _, invitation := range circle.PendingInvitations {
			rows = append(rows, []string{invitation.ID, cmd.ForTerminal(invitation.InvitedUsername), invitation.MemberRole, invitation.ExpiresAt.Format("2006-01-02")})
		}
		return cmd.PrintTable([]string{"INVITATION", "USERNAME", "AS", "EXPIRES"}, rows)
	}
	return nil
}

func runCircleCreate(ctx context.Context, command *cli.Command) error {
	name := strings.TrimSpace(strings.Join(command.Args().Slice(), " "))
	if name == "" {
		return cmd.Usage("what is it called? usage: teanode circle create --kind <kind> <name>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circle, err := client.CreateCircle(ctx, connection, name, command.String("kind"))
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circle)
	}
	fmt.Printf("made %s: %s\n", cmd.CircleDescription(circle), circle.ID)
	return nil
}

func runCircleRename(ctx context.Context, command *cli.Command) error {
	arguments := command.Args().Slice()
	if len(arguments) < 2 || strings.TrimSpace(strings.Join(arguments[1:], " ")) == "" {
		return cmd.Usage("usage: teanode circle rename <circle-id> <name>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circle, err := client.RenameCircle(ctx, connection, arguments[0], strings.TrimSpace(strings.Join(arguments[1:], " ")))
	if err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+arguments[0])
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circle)
	}
	fmt.Printf("renamed to %s\n", cmd.CircleDescription(circle))
	return nil
}

func runCircleDelete(ctx context.Context, command *cli.Command) error {
	circleId := command.Args().First()
	if circleId == "" {
		return cmd.Usage("which circle? usage: teanode circle delete <circle-id>")
	}
	if err := cmd.Confirm(command, "This deletes the circle for everybody in it, with its invitations, calendar, albums, chat and address book with every contact in it. What its members shared with it, and with anyone they then share no other circle with, ends and does not come back."); err != nil {
		return err
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.DeleteCircle(ctx, connection, circleId); err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+circleId)
	}
	fmt.Println("deleted the circle")
	return nil
}

func runCircleInvite(ctx context.Context, command *cli.Command) error {
	arguments := command.Args().Slice()
	if len(arguments) != 2 {
		return cmd.Usage("usage: teanode circle invite <circle-id> <username> [--admin]")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.InviteToCircle(ctx, connection, arguments[0], arguments[1], circleMemberRole(command)); err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+arguments[0])
	}
	// The same words whoever the username is, as the server's answer is.
	fmt.Printf("invitation sent to %s, if that account exists; they join when they accept\n", cmd.ForTerminal(arguments[1]))
	return nil
}

func runCircleInvitations(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	invitations, err := client.ListCircleInvitations(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(invitations)
	}
	if len(invitations) == 0 {
		fmt.Println("no invitations waiting")
		return nil
	}
	rows := make([][]string, 0, len(invitations))
	for _, invitation := range invitations {
		rows = append(rows, []string{invitation.ID, cmd.ForTerminal(invitation.CircleName), invitation.CircleKind, cmd.ForTerminal(invitation.InvitedByName), invitation.MemberRole, invitation.ExpiresAt.Format("2006-01-02")})
	}
	return cmd.PrintTable([]string{"INVITATION", "CIRCLE", "KIND", "FROM", "AS", "EXPIRES"}, rows)
}

func runCircleAccept(ctx context.Context, command *cli.Command) error {
	invitationId := command.Args().First()
	if invitationId == "" {
		return cmd.Usage("which invitation? usage: teanode circle accept <invitation-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circle, err := client.AnswerCircleInvitation(ctx, connection, invitationId, true)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "invitation "+invitationId)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circle)
	}
	fmt.Printf("joined %s: %s\n", cmd.CircleDescription(circle), circle.ID)
	if hint := circleSharingHint(circle.CircleKind); hint != "" {
		fmt.Println(hint)
	}
	return nil
}

// circleSharingHint says what can be shared with a circle just joined, and
// the commands that do it: a family shares the calendar and where they are,
// colleagues the calendar. The CLI does not know what the account may use, so
// it says "if your account may", where the dashboard and the app leave out
// what is not allowed. Empty for any other circle.
func circleSharingHint(circleKind string) string {
	switch models.CircleKind(circleKind) {
	case models.CircleKindFamily:
		return "you can share your calendar and where you are with it, if your account may use them: teanode calendar share, teanode location share"
	case models.CircleKindColleagues:
		return "you can share your calendar with it, if your account may use it: teanode calendar share"
	}
	return ""
}

func runCircleDecline(ctx context.Context, command *cli.Command) error {
	invitationId := command.Args().First()
	if invitationId == "" {
		return cmd.Usage("which invitation? usage: teanode circle decline <invitation-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if _, err := client.AnswerCircleInvitation(ctx, connection, invitationId, false); err != nil {
		return cmd.DescribeNotFound(command, err, "invitation "+invitationId)
	}
	fmt.Println("declined")
	return nil
}

func runCircleWithdraw(ctx context.Context, command *cli.Command) error {
	invitationId := command.Args().First()
	if invitationId == "" {
		return cmd.Usage("which invitation? usage: teanode circle withdraw <invitation-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.WithdrawCircleInvitation(ctx, connection, invitationId); err != nil {
		return cmd.DescribeNotFound(command, err, "invitation "+invitationId)
	}
	fmt.Println("withdrew the invitation")
	return nil
}

func runCircleRole(ctx context.Context, command *cli.Command) error {
	arguments := command.Args().Slice()
	if len(arguments) != 3 || (arguments[2] != "admin" && arguments[2] != "member") {
		return cmd.Usage("usage: teanode circle role <circle-id> <username> admin|member")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circle, err := client.SetCircleMemberRole(ctx, connection, arguments[0], arguments[1], arguments[2])
	if err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+arguments[0])
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circle)
	}
	fmt.Printf("%s is now %s of %s\n", cmd.ForTerminal(arguments[1]), arguments[2], cmd.CircleDescription(circle))
	return nil
}

func runCircleRemove(ctx context.Context, command *cli.Command) error {
	arguments := command.Args().Slice()
	if len(arguments) != 2 {
		return cmd.Usage("usage: teanode circle remove <circle-id> <username>")
	}
	if err := cmd.Confirm(command, fmt.Sprintf("This takes %s out of the circle. What they shared with it, and with anyone they then share no other circle with, ends and does not come back if they join again.", cmd.ForTerminal(arguments[1]))); err != nil {
		return err
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if _, err := client.RemoveCircleMember(ctx, connection, arguments[0], arguments[1]); err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+arguments[0])
	}
	fmt.Printf("removed %s\n", cmd.ForTerminal(arguments[1]))
	return nil
}

func runCircleLeave(ctx context.Context, command *cli.Command) error {
	circleId := command.Args().First()
	if circleId == "" {
		return cmd.Usage("which circle? usage: teanode circle leave <circle-id>")
	}
	if err := cmd.Confirm(command, "This takes you out of the circle, and the last person to leave deletes it. What you shared with it, and with anyone you then share no other circle with, ends and does not come back if you join again."); err != nil {
		return err
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.LeaveCircle(ctx, connection, circleId); err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+circleId)
	}
	fmt.Println("left the circle")
	return nil
}

func runCirclePeople(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	people, err := client.ListCirclePeople(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(people)
	}
	if len(people) == 0 {
		fmt.Println("you share a circle with nobody yet")
		return nil
	}
	rows := make([][]string, 0, len(people))
	for _, person := range people {
		// Somebody with no display name is shown by their username, as the
		// dashboard shows them.
		name := person.Name
		if name == "" {
			name = person.Username
		}
		rows = append(rows, []string{cmd.ForTerminal(person.Username), cmd.ForTerminal(name), cmd.ForTerminal(person.RelationshipWord)})
	}
	return cmd.PrintTable([]string{"USERNAME", "NAME", "RELATIONSHIP"}, rows)
}

// relationshipTermsHelp lists the words a relationship can be said with, one
// line for each kind: the neutral word first, then the others in the order
// models gives them, as they are typed.
func relationshipTermsHelp() string {
	var lines []string
	var line []string
	var lineKind models.RelationshipKind
	flush := func() {
		if len(line) > 0 {
			lines = append(lines, "  "+strings.Join(line, ", "))
		}
		line = nil
	}
	for _, term := range models.RelationshipTerms() {
		if term.RelationshipKind != lineKind {
			flush()
			lineKind = term.RelationshipKind
		}
		line = append(line, term.Term)
	}
	flush()
	return strings.Join(lines, "\n")
}

// youAndThem says what a person is to the signed-in account and what the
// signed-in account is to them: "Sam Lee is your father; they will see you
// as their son." The second word is the opposite kind in the gender of the
// signed-in account's own pronoun, neutral when they have not said, which is
// what the other person is shown.
func youAndThem(person *client.CircleMember, pronoun string) string {
	name := person.Name
	if name == "" {
		name = person.Username
	}
	opposite := models.RelationshipKind(person.RelationshipKind).Opposite()
	return fmt.Sprintf("%s is your %s; they will see you as their %s.", cmd.ForTerminal(name), person.RelationshipWord, opposite.Word(models.Pronoun(pronoun).TermGender()))
}

func runCircleRelate(ctx context.Context, command *cli.Command) error {
	arguments := command.Args().Slice()
	if len(arguments) != 2 {
		return cmd.Usage("usage: teanode circle relate <username> <relationship>; teanode circle relate --help lists the relationships")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	person, err := client.SetPersonRelationship(ctx, connection, arguments[0], arguments[1])
	if err != nil {
		return cmd.DescribeNotFound(command, err, "person "+arguments[0])
	}
	if command.Bool("json") {
		return cmd.PrintJSON(person)
	}
	// What the other person sees is worded by how the signed-in account is
	// described. An account that cannot be read (a locally minted token has
	// none) is worded neutrally, as an account that has not said.
	pronoun := ""
	if current, err := client.GetCurrentUser(ctx, connection); err == nil && current != nil {
		pronoun = current.Pronoun
	}
	fmt.Println(youAndThem(person, pronoun))
	return nil
}

func runCircleUnrelate(ctx context.Context, command *cli.Command) error {
	username := command.Args().First()
	if username == "" || command.Args().Len() != 1 {
		return cmd.Usage("usage: teanode circle unrelate <username>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	isRemoved, err := client.RemovePersonRelationship(ctx, connection, username)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "person "+username)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]bool{"isRemoved": isRemoved})
	}
	if !isRemoved {
		fmt.Printf("nothing was said between you and %s\n", cmd.ForTerminal(username))
		return nil
	}
	fmt.Printf("took away how you and %s are related; they are told, at most once a day\n", cmd.ForTerminal(username))
	return nil
}

func runCircleAdd(ctx context.Context, command *cli.Command) error {
	arguments := command.Args().Slice()
	if len(arguments) != 2 {
		return cmd.Usage("usage: teanode circle add <circle-id> <username> [--admin]")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	circle, err := client.AddCircleMember(ctx, connection, arguments[0], arguments[1], circleMemberRole(command))
	if err != nil {
		return cmd.DescribeNotFound(command, err, "circle "+arguments[0]+" or account "+arguments[1])
	}
	if command.Bool("json") {
		return cmd.PrintJSON(circle)
	}
	fmt.Printf("put %s in %s\n", cmd.ForTerminal(arguments[1]), cmd.CircleDescription(circle))
	return nil
}
