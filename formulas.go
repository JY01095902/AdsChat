package main

var formulasText = `
Available Creative Formulas:

【BRAND】Type Formulas (for brand storytelling - show brand spirit):
  1. Filmline (Value: Filmline)
     Description: [3] shots begining with a famous line that emotionally engage viewers and increase brand recall.
     Total Shots: 3
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Filmline.mp4

  2. Themepark-Slow (Value: Themepark-Slow)
     Description: [6] shots of cinematic storytelling that build emotional depth, boosting conversions.
     Total Shots: 6
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Themepark-Slow.mp4

  3. Themepark-Fast (Value: Themepark-Fast)
     Description: [8] shots of fast contrasting scenes that emotionally engage viewers and keep them hooked.
     Total Shots: 8
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Themepark-Fast.mp4

  4. Personification (Value: Personification)
     Description: [5] shots turning products into relatable characters, making your brand unforgettable and increasing engagement.
     Total Shots: 5
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Personification.mp4

【FEATURE】Type Formulas (for feature demonstration - introduce a feature):
  1. Comparison (Value: Comparison)
     Description: [4] shots showing clear contrasts, helping customers make quick, confident purchase decisions.
     Total Shots: 4
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Comparison.mp4

【VIRAL】Type Formulas (for viral content - produce a viral video):
  1. Dreamland (Value: Dreamland)
     Description: [6] surreal shots that immerse viewers in a magical world, leaving a lasting impression that drives conversion.
     Total Shots: 6
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Dreamland.mp4

  2. Surreal (Value: Surreal)
     Description: [5] shots to make your real-world product feel strangely surreal — and emotionally unforgettable.
     Total Shots: 5
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Surreal.mp4

【KNOWLEDGE】Type Formulas (for knowledge/education - present knowledge):
  1. Evolution Story (Value: History)
     Description: [10] shots to reveal how this product evolved through time — a story of innovation, culture, and timeless charm.
     Total Shots: 10
     Demo Video: https://appcom.minus-ai.com/videos/format_video/History.mp4

  2. Sci-Imagine (Value: Sci-Imagine)
     Description: [9] shots to unfold a science-rooted explanation that pulls viewers in and makes every feature feel alive.
     Total Shots: 9
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Sci-Imagine.mp4

【DESIGN】Type Formulas (for product showcase - show design):
  1. Showtime-Virtual (Value: Showtime-Virtual)
     Description: [6] dynamic shots to reveal every angle of the product in a magical, immersive space — designed to spark curiosity.
     Total Shots: 7
     Default Model: kling-v2.1
     Note: Includes final image frame
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Showtime-Virtual.mp4

  2. Showtime-Reality (Value: Showtime-Reality)
     Description: [7] shots to highlight the product's details from various angles in different real-world settings.
     Total Shots: 8
     Default Model: kling-v2.1
     Note: Includes final image frame
     Demo Video: https://appcom.minus-ai.com/videos/format_video/Showtime-Reality.mp4

Selection Guidelines:
- For brand storytelling (show brand spirit): Choose Filmline, Themepark-Slow, Themepark-Fast, or Personification
- For feature demonstration (introduce a feature): Choose Comparison
- For viral content (produce a viral video): Choose Dreamland or Surreal
- For knowledge/education (present knowledge): Choose Evolution Story or Sci-Imagine
- For product showcase (show design): Choose Showtime-Virtual or Showtime-Reality
- Always recommend the formula that best matches the user's video ad goal type (from Phase 2) and creative needs.
- When recommending, briefly explain why this formula fits their goal and creative direction.
`

var formulas = `
[
	{
	  "value": "Filmline",
	  "label": "Filmline",
	  "title": "[3] shots begining with a famous line that emotionally engage viewers and increase brand recall.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Filmline.mp4",
	  "totalFrames": 3,
	  "type": ["brand"]
	},
	{
	  "value": "Themepark-Slow",
	  "label": "Themepark-Slow",
	  "title": "[6] shots of cinematic storytelling that build emotional depth, boosting conversions.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Themepark-Slow.mp4",
	  "totalFrames": 6,
	  "type": ["brand"]
	},
	{
	  "value": "Themepark-Fast",
	  "label": "Themepark-Fast",
	  "title": "[8] shots of fast contrasting scenes that emotionally engage viewers and keep them hooked.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Themepark-Fast.mp4",
	  "totalFrames": 8,
	  "type": ["brand"]
	},
	{
	  "value": "Comparison",
	  "label": "Comparison",
	  "title": "[4] shots showing clear contrasts, helping customers make quick, confident purchase decisions.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Comparison.mp4",
	  "totalFrames": 4,
	  "type": ["feature"]
	},
	{
	  "value": "Personification",
	  "label": "Personification",
	  "title": "[5] shots turning products into relatable characters, making your brand unforgettable and increasing engagement.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Personification.mp4",
	  "totalFrames": 5,
	  "type": ["brand"]
	},
	{
	  "value": "Dreamland",
	  "label": "Dreamland",
	  "title": "[6] surreal shots that immerse viewers in a magical world, leaving a lasting impression that drives conversion.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Dreamland.mp4",
	  "totalFrames": 6,
	  "type": ["viral"]
	},
	{
	  "value": "History",
	  "label": "Evolution Story",
	  "title": "[10] shots to reveal how this product evolved through time — a story of innovation, culture, and timeless charm.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/History.mp4",
	  "totalFrames": 10,
	  "type": ["knowledge"]
	},
	{
	  "value": "Showtime-Virtual",
	  "label": "Showtime-Virtual",
	  "title": "[6] dynamic shots to reveal every angle of the product in a magical, immersive space — designed to spark curiosity.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Showtime-Virtual.mp4",
	  "hasLastImage": true,
	  "defaultModel": "kling-v2.1",
	  "totalFrames": 7,
	  "type": ["design"]
	},
	{
	  "value": "Showtime-Reality",
	  "label": "Showtime-Reality",
	  "title": "[7] shots to highlight the product’s details from various angles in different real-world settings.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Showtime-Reality.mp4",
	  "hasLastImage": true,
	  "defaultModel": "kling-v2.1",
	  "totalFrames": 8,
	  "type": ["design"]
	},
	{
	  "value": "Sci-Imagine",
	  "label": "Sci-Imagine",
	  "title": "[9] shots to unfold a science-rooted explanation that pulls viewers in and makes every feature feel alive.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Sci-Imagine.mp4",
	  "totalFrames": 9,
	  "type": ["knowledge"]
	},
	{
	  "value": "Surreal",
	  "label": "Surreal",
	  "title": "[5] shots to make your real-world product feel strangely surreal — and emotionally unforgettable.",
	  "video": "https://appcom.minus-ai.com/videos/format_video/Surreal.mp4",
	  "totalFrames": 5,
	  "type": ["viral"]
	}
  ]
`
