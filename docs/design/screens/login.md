# Sign in
Route: `/login?from=<path>`          Roles: anyone signed out
Question it answers: how do I get in?
Primary action: Sign in.        Secondary actions: none (no self sign-up; the first admin is created through the API).
Entry points: any route while signed out.        Exits: `from` or `/`.

## Content
GoOps logo, title "Sign in", helper "Use the account your administrator created.", fields E-mail and Password (labels above), button "Sign in" - `POST /auth/login`; the session is in httpOnly cookies only.

## States
Submitting: the button shows a busy state and ignores repeat presses.  Wrong credentials (401/400): "E-mail or password is incorrect." under the form; both fields are kept.  Other failures (rate limit, lockout, server unreachable): the plain message from the problem detail or the transport error; submit again to retry.  Validation on submit: "Enter your e-mail address." / "Enter your password."

## Interaction and a11y
Autofocus on E-mail; autofill hints for e-mail and password.

## Acceptance criteria
- After sign-in from `/login?from=/devices/x`, the user lands on `/devices/x`.
- A signed-in user who opens `/login` is sent to `/`.
