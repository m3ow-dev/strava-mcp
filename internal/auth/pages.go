package auth

import "strings"

// baseStyles is the shared stylesheet of the OAuth pages.
const baseStyles = `
    * {
        margin: 0;
        padding: 0;
        box-sizing: border-box;
    }
    body {
        font-family: 'Segoe UI', -apple-system, BlinkMacSystemFont, Roboto, 'Helvetica Neue', sans-serif;
        background: linear-gradient(135deg, #1a1a2e 0%, #16213e 50%, #0f3460 100%);
        min-height: 100vh;
        display: flex;
        align-items: center;
        justify-content: center;
        color: #e8e8e8;
    }
    .container {
        background: rgba(255, 255, 255, 0.05);
        backdrop-filter: blur(10px);
        border: 1px solid rgba(255, 255, 255, 0.1);
        border-radius: 20px;
        padding: 40px;
        max-width: 480px;
        width: 90%;
        box-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.5);
    }
    .logo {
        font-size: 48px;
        margin-bottom: 20px;
        text-align: center;
    }
    h1 {
        font-size: 24px;
        font-weight: 600;
        margin-bottom: 12px;
        text-align: center;
        background: linear-gradient(135deg, #fc4c02, #ff6b35);
        -webkit-background-clip: text;
        -webkit-text-fill-color: transparent;
        background-clip: text;
    }
    p {
        color: #a0a0a0;
        text-align: center;
        margin-bottom: 24px;
        line-height: 1.6;
    }
    .form-group {
        margin-bottom: 20px;
    }
    label {
        display: block;
        margin-bottom: 8px;
        font-size: 14px;
        font-weight: 500;
        color: #c0c0c0;
    }
    input {
        width: 100%;
        padding: 14px 16px;
        border: 1px solid rgba(255, 255, 255, 0.1);
        border-radius: 10px;
        background: rgba(0, 0, 0, 0.3);
        color: #fff;
        font-size: 16px;
        transition: border-color 0.2s, box-shadow 0.2s;
    }
    input:focus {
        outline: none;
        border-color: #fc4c02;
        box-shadow: 0 0 0 3px rgba(252, 76, 2, 0.2);
    }
    input::placeholder {
        color: #666;
    }
    button {
        width: 100%;
        padding: 14px 24px;
        background: linear-gradient(135deg, #fc4c02, #ff6b35);
        color: white;
        border: none;
        border-radius: 10px;
        font-size: 16px;
        font-weight: 600;
        cursor: pointer;
        transition: transform 0.2s, box-shadow 0.2s;
    }
    button:hover {
        transform: translateY(-2px);
        box-shadow: 0 10px 20px -5px rgba(252, 76, 2, 0.4);
    }
    button:active {
        transform: translateY(0);
    }
    .help-text {
        font-size: 13px;
        color: #888;
        margin-top: 8px;
    }
    .help-text a {
        color: #fc4c02;
        text-decoration: none;
    }
    .help-text a:hover {
        text-decoration: underline;
    }
    .success-icon {
        font-size: 64px;
        text-align: center;
        margin-bottom: 20px;
    }
    .error-icon {
        font-size: 64px;
        text-align: center;
        margin-bottom: 20px;
    }
    .error-message {
        background: rgba(220, 38, 38, 0.2);
        border: 1px solid rgba(220, 38, 38, 0.3);
        border-radius: 10px;
        padding: 16px;
        margin-bottom: 20px;
        color: #fca5a5;
    }
`

const pageStart = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>`

// page wraps body in the shared document skeleton with the shared stylesheet.
func page(title, extraStyles, body string) string {
	var b strings.Builder
	b.WriteString(pageStart)
	b.WriteString(title)
	b.WriteString("</title>\n    <style>")
	b.WriteString(baseStyles)
	b.WriteString(extraStyles)
	b.WriteString("</style>\n</head>\n<body>\n")
	b.WriteString(body)
	b.WriteString("</body>\n</html>")
	return b.String()
}

// setupPage is the form for entering the Client ID and Client Secret. errMsg,
// if any, is shown above the form.
func setupPage(errMsg string) string {
	errorHTML := ""
	if errMsg != "" {
		errorHTML = `<div class="error-message">` + escapeHTML(errMsg) + `</div>`
	}
	body := `    <div class="container">
        <div class="logo">🏃‍♂️</div>
        <h1>Connect to Strava</h1>
        <p>Enter your Strava API credentials to connect your account.</p>
        ` + errorHTML + `
        <form method="POST" action="/setup">
            <div class="form-group">
                <label for="clientId">Client ID</label>
                <input type="text" id="clientId" name="clientId" placeholder="Your Strava Client ID" required>
            </div>
            <div class="form-group">
                <label for="clientSecret">Client Secret</label>
                <input type="password" id="clientSecret" name="clientSecret" placeholder="Your Strava Client Secret" required>
            </div>
            <button type="submit">Continue to Strava →</button>
            <p class="help-text">
                Don't have API credentials?
                <a href="https://www.strava.com/settings/api" target="_blank">Create a Strava App</a>
            </p>
        </form>
    </div>
`
	return page("Connect Strava - Setup", "", body)
}

// successPage confirms a successful authorization, greeting athleteName when
// Strava reported one.
func successPage(athleteName string) string {
	greeting := "Authentication successful!"
	if athleteName != "" {
		greeting = "Welcome, " + escapeHTML(athleteName) + "!"
	}
	body := `    <div class="container">
        <div class="success-icon">✅</div>
        <h1>` + greeting + `</h1>
        <p>Your Strava account is now connected. You can close this tab and return to your chat.</p>
        <p style="font-size: 14px; color: #666;">
            Try saying "Show me my recent activities" to get started!
        </p>
    </div>
    <script>
        // Auto-close after 5 seconds
        setTimeout(() => {
            window.close();
        }, 5000);
    </script>
`
	return page("Connected to Strava!", "", body)
}

// errorPage explains a failed authorization. details, if any, is shown below
// the message.
func errorPage(message, details string) string {
	detailsHTML := ""
	if details != "" {
		detailsHTML = `<p class="help-text">` + escapeHTML(details) + `</p>`
	}
	body := `    <div class="container">
        <div class="error-icon">❌</div>
        <h1>Connection Failed</h1>
        <div class="error-message">` + escapeHTML(message) + `</div>
        ` + detailsHTML + `
        <button onclick="window.location.href='/setup?reset=true'">Try Again</button>
    </div>
`
	return page("Connection Failed", "", body)
}

// credentialsExistPage offers to continue with the saved application
// credentials or to re-enter them.
func credentialsExistPage(clientID string) string {
	const extraStyles = `
        .btn-secondary {
            background: transparent;
            border: 1px solid rgba(255, 255, 255, 0.2);
            margin-top: 12px;
        }
        .btn-secondary:hover {
            background: rgba(255, 255, 255, 0.05);
            box-shadow: none;
            transform: none;
        }
        .credential-info {
            background: rgba(255, 255, 255, 0.05);
            border-radius: 10px;
            padding: 12px 16px;
            margin-bottom: 24px;
            font-size: 14px;
            color: #a0a0a0;
            text-align: center;
        }
    `
	body := `    <div class="container">
        <div class="logo">🏃‍♂️</div>
        <h1>Connect to Strava</h1>
        <p>You already have saved API credentials.</p>
        <div class="credential-info">Client ID: ` + escapeHTML(clientID) + `</div>
        <button onclick="window.location.href='/auth'">Continue to Strava →</button>
        <button class="btn-secondary" onclick="window.location.href='/setup?reset=true'">Re-enter credentials</button>
    </div>
`
	return page("Connect Strava", extraStyles, body)
}

// escapeHTML neutralises the characters that could break out of the page.
func escapeHTML(text string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#039;",
	).Replace(text)
}
