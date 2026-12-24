package onboarding

func (intro *Intro) Step() int { return intro.step }

func (intro *Intro) ClickTheme(index int) { intro.themes[index].Click() }

func (intro *Intro) ClickNext() { intro.next.Click() }

func (intro *Intro) SetPasswords(pass, confirm string) {
	intro.password.SetText(pass)
	intro.confirm.SetText(confirm)
}

func (intro *Intro) PasswordError() string { return intro.passErr }
