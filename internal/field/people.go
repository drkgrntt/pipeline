package field

// SQL for showing who did something. Each takes column names from the calling
// package, never user input. People are only named while they are members of
// the row's org, and only when that org has two or more people.

// Shared is true when the org in column org has two or more members.
func Shared(org string) string {
	return `(SELECT count(*) FROM memberships n WHERE n.org_id = ` + org + `) > 1`
}

// Person is the name to show for the user in column user: their email before
// the "@", or ”.
func Person(user, org string) string {
	return `COALESCE((SELECT split_part(u.email, '@', 1) FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.user_id = ` + user + ` AND m.org_id = ` + org + ` AND ` + Shared(org) + `), '')`
}

// Member is the user in column user if still a member of the org, else NULL.
func Member(user, org string) string {
	return `(SELECT mm.user_id FROM memberships mm WHERE mm.user_id = ` + user + ` AND mm.org_id = ` + org + `)`
}
