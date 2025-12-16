package linkedin

type Selectors struct{}

var S = &Selectors{}

func (s *Selectors) LoginEmail() []string {
	return []string{
		"#username",
		"input[name='session_key']",
		"input[autocomplete='username']",
	}
}

func (s *Selectors) LoginPassword() []string {
	return []string{
		"#password",
		"input[name='session_password']",
		"input[type='password']",
	}
}

func (s *Selectors) LoginButton() []string {
	return []string{
		"button[type='submit']",
		"button[data-litms-control-urn='login-submit']",
		".login__form_action_container button",
	}
}

func (s *Selectors) SearchInput() []string {
	return []string{
		"input.search-global-typeahead__input",
		"input[placeholder*='Search']",
		"input[aria-label*='Search']",
		".search-global-typeahead input",
	}
}

func (s *Selectors) SearchResultsPeople() []string {
	return []string{
		"li.reusable-search__result-container",
		".search-results-container li.reusable-search__result-container",
		"ul.reusable-search__entity-result-list > li",
		".scaffold-layout__list-container li",
		"div[data-view-name='search-entity-result-universal-template']",
		"li[class*='result-container']",
	}
}

func (s *Selectors) ProfileLink() []string {
	return []string{
		"a.app-aware-link[href*='/in/']",
		".entity-result__title-text a",
		"span.entity-result__title-text a",
		"a[href*='/in/'][class*='app-aware-link']",
		".entity-result a[href*='/in/']",
	}
}

func (s *Selectors) ProfileName() []string {
	return []string{
		"h1.text-heading-xlarge",
		".pv-top-card--list li:first-child",
		".pv-text-details__left-panel h1",
		"h1[class*='inline']",
		"section.pv-top-card h1",
		".artdeco-entity-lockup__title",
		"[data-generated-suggestion-target] h1",
	}
}

func (s *Selectors) ProfileHeadline() []string {
	return []string{
		".pv-top-card--list-bullet li",
		".text-body-medium.break-words",
		".pv-text-details__left-panel .text-body-medium",
	}
}

func (s *Selectors) ProfileCompany() []string {
	return []string{
		".pv-top-card--experience-list-item",
		"[aria-label*='Current company']",
		".pv-text-details__right-panel .text-body-small",
	}
}

func (s *Selectors) ProfileLocation() []string {
	return []string{
		".pv-top-card--list-bullet li:last-child",
		".text-body-small.t-black--light",
		"span.text-body-small.inline",
	}
}

func (s *Selectors) ConnectButton() []string {
	return []string{
		"button[aria-label*='connect' i]",
		"button[aria-label*='Connect']",
		"button[aria-label*='Invite']",
		"main button:has-text('Connect')",
		"button.artdeco-button--primary:has-text('Connect')",
		"div.pvs-profile-actions button:has-text('Connect')",
		"section.artdeco-card button:has-text('Connect')",
		"li-icon[type='connect']",
	}
}

func (s *Selectors) ConnectButtonRegex() string {
	return `(?i)(connect|invite)`
}

func (s *Selectors) AddNoteButton() []string {
	return []string{
		"button[aria-label='Add a note']",
		"button:has-text('Add a note')",
		".artdeco-modal button:has-text('Add a note')",
		"div[role='dialog'] button:has-text('Add a note')",
	}
}

func (s *Selectors) NoteTextarea() []string {
	return []string{
		"textarea[name='message']",
		"textarea#custom-message",
		".send-invite__custom-message textarea",
		"textarea.connect-button-send-invite__custom-message",
		"div[role='dialog'] textarea",
	}
}

func (s *Selectors) SendInviteButton() []string {
	return []string{
		// Primary send buttons in modal
		"button[aria-label='Send invitation']",
		"button[aria-label='Send without a note']",
		"button[aria-label='Send now']",
		"button[aria-label='Send']",
		// Text-based matches for modal buttons
		"div[role='dialog'] button:has-text('Send without a note')",
		"div[role='dialog'] button:has-text('Send now')",
		"div[role='dialog'] button:has-text('Send')",
		// Primary action button in modal footer
		".artdeco-modal__actionbar button.artdeco-button--primary",
		"div[role='dialog'] button.artdeco-button--primary",
		// Generic modal send button patterns
		".send-invite button[type='submit']",
		"form.send-invite button.artdeco-button--primary",
	}
}

func (s *Selectors) MessageButton() []string {
	return []string{
		"button[aria-label*='Message']",
		"button:has-text('Message')",
		".pvs-profile-actions button:has-text('Message')",
	}
}

func (s *Selectors) MessageTextarea() []string {
	return []string{
		".msg-form__contenteditable",
		"div[role='textbox'][contenteditable='true']",
		".msg-form__msg-content-container div[contenteditable]",
	}
}

func (s *Selectors) SendMessageButton() []string {
	return []string{
		"button.msg-form__send-button",
		"button[type='submit'].msg-form__send-button",
		"button:has-text('Send'):not([disabled])",
	}
}

func (s *Selectors) ConnectionsTab() []string {
	return []string{
		"a[href*='/mynetwork/invite-connect/connections/']",
		".mn-connections-summary a",
		"a:has-text('Connections')",
	}
}

func (s *Selectors) PendingInvitations() []string {
	return []string{
		".mn-invitation-list li",
		".invitation-card",
		"[data-control-name='pending_invite']",
	}
}

func (s *Selectors) NetworkTab() []string {
	return []string{
		"a[href='/mynetwork/']",
		"#mynetwork-nav-item",
		"a:has-text('My Network')",
	}
}

func (s *Selectors) Pagination() []string {
	return []string{
		".artdeco-pagination",
		"button[aria-label='Next']",
		".search-results__pagination button",
	}
}

func (s *Selectors) NextPageButton() []string {
	return []string{
		"button[aria-label='Next']",
		".artdeco-pagination__button--next",
		"li.artdeco-pagination__indicator--number.selected + li button",
	}
}

func (s *Selectors) FeedIndicator() []string {
	return []string{
		".feed-identity-module",
		".scaffold-layout__main",
		".global-nav__me",
	}
}

func (s *Selectors) CaptchaContainer() []string {
	return []string{
		"#captcha",
		".captcha-container",
		"iframe[src*='recaptcha']",
		".g-recaptcha",
	}
}

func (s *Selectors) CheckpointContainer() []string {
	return []string{
		".challenge",
		"[data-challenge]",
		".security-verification",
	}
}

func (s *Selectors) ErrorMessage() []string {
	return []string{
		".artdeco-inline-feedback--error",
		".error-container",
		"[role='alert']",
	}
}

func (s *Selectors) Modal() []string {
	return []string{
		".artdeco-modal",
		"[role='dialog']",
		".modal-overlay",
	}
}

func (s *Selectors) ModalClose() []string {
	return []string{
		".artdeco-modal__dismiss",
		"button[aria-label='Dismiss']",
		"button[aria-label='Close']",
	}
}

func (s *Selectors) WithdrawButton() []string {
	return []string{
		"button[aria-label*='Withdraw']",
		"button:has-text('Withdraw')",
	}
}

func (s *Selectors) PendingButton() []string {
	return []string{
		"button[aria-label*='Pending']",
		"button:has-text('Pending')",
	}
}

func (s *Selectors) MoreActionsButton() []string {
	return []string{
		"button[aria-label='More actions']",
		".pvs-profile-actions__overflow-toggle",
		"button:has([data-icon='overflow-web-ios'])",
	}
}

func (s *Selectors) DropdownConnect() []string {
	return []string{
		".artdeco-dropdown__item:has-text('Connect')",
		"[role='menuitem']:has-text('Connect')",
	}
}
