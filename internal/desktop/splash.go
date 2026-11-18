package desktop

import "time"

const (
	// SplashMinimum is hoe lang het splash screen er minstens staat, ook als het hoofdvenster eerder
	// klaar is; anders flitst het alleen.
	SplashMinimum = 2 * time.Second

	// SplashTimeout is hoe lang het hoofdvenster er maximaal over mag doen. Meldt de frontend zich
	// niet, dan verschijnt het venster toch, zodat de app nooit onzichtbaar blijft.
	SplashTimeout = 15 * time.Second

	// SplashWidth is de breedte van het venster van het splash screen, in pixels.
	SplashWidth = 320
	// SplashHeight is de hoogte ervan.
	SplashHeight = 180
)

// SplashRemaining is hoe lang het hoofdvenster nog wacht voordat het het splash screen vervangt.
func SplashRemaining(shownAt, now time.Time) time.Duration {
	return max(0, SplashMinimum-now.Sub(shownAt))
}

// SplashHTML is de pagina van het splash screen. Hij laadt niets van buiten: er is nog geen
// stylesheet, lettertype of afbeelding. De kleuren volgen het thema van het systeem, want het
// gekozen thema van de app staat in de frontend en die draait nog niet. Het balkje is versiering,
// geen voortgang, dus met `prefers-reduced-motion` staat het stil.
func SplashHTML() string {
	return `<!doctype html>
<html lang="nl">
  <head>
    <meta charset="utf-8" />
    <title>Git Client MX</title>
    <style>
      :root {
        --bg: #ffffff;
        --surface: #eceef1;
        --border: #d9dce1;
        --text: #1f2328;
        --muted: #636b76;
        --accent: #2f6fde;
      }
      @media (prefers-color-scheme: dark) {
        :root {
          --bg: #18191c;
          --surface: #2a2c31;
          --border: #2f3136;
          --text: #e3e5e8;
          --muted: #959ba5;
          --accent: #5a8ff0;
        }
      }
      * {
        margin: 0;
        box-sizing: border-box;
      }
      html,
      body {
        height: 100%;
        overflow: hidden;
        background: transparent;
      }
      body {
        font-family: 'Segoe UI', system-ui, -apple-system, sans-serif;
        user-select: none;
        cursor: default;
      }
      .card {
        display: flex;
        width: 100%;
        height: 100%;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        gap: 18px;
        border: 1px solid var(--border);
        border-radius: 12px;
        background: var(--bg);
      }
      .wordmark {
        font-size: 19px;
        font-weight: 600;
        letter-spacing: -0.02em;
        color: var(--text);
      }
      .wordmark span {
        color: var(--accent);
      }
      .tagline {
        font-size: 12px;
        color: var(--muted);
      }
      .track {
        position: relative;
        width: 168px;
        height: 3px;
        overflow: hidden;
        border-radius: 999px;
        background: var(--surface);
      }
      .track::after {
        content: '';
        position: absolute;
        inset: 0 auto 0 0;
        width: 40%;
        border-radius: inherit;
        background: var(--accent);
        animation: slide 1.15s ease-in-out infinite;
      }
      @keyframes slide {
        from {
          transform: translateX(-100%);
        }
        to {
          transform: translateX(250%);
        }
      }
      @media (prefers-reduced-motion: reduce) {
        .track::after {
          width: 100%;
          opacity: 0.5;
          animation: none;
        }
      }
    </style>
  </head>
  <body>
    <div class="card">
      <div class="wordmark">Git <span>Client</span> MX</div>
      <div class="tagline">Bezig met opstarten…</div>
      <div class="track"></div>
    </div>
  </body>
</html>
`
}
