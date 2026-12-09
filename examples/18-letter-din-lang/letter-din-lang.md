---
letter: din-lang
lang: de
from: [Erika Mustermann, Heidestraße 17, 51147 Köln]
email: erika.mustermann@example.org
phone: 0221 4710 123
place: Köln
date: 9. Dezember 2026
to:
  - Setzerei Beispiel GmbH
  - Kundenservice
  - Herrn Max Mustermann
  - Am Bleisatz 3
  - 12345 Musterstadt
title: Ihre Lieferung vom 2. Dezember
closing: Mit freundlichen Grüßen
---

Sehr geehrter Herr Mustermann,

vielen Dank für die schnelle Lieferung. Leider fehlt im Paket der Winkelhaken, den der Lieferschein als versandt aufführt. Bitte senden Sie ihn nach oder schreiben Sie mir den Betrag gut.

Dieser Brief zeigt, was `letter: din-lang` setzt: einen Brief für einen Fensterumschlag DIN lang, gedrittelt gefaltet. Absender, Anschrift, Ort und Datum, Betreff und Grußformel stehen in der Front Matter, nicht im Text. Die Marke am linken Rand zeigt, wo das Blatt zuerst gefaltet wird; danach wird der Rest zur Hälfte gefaltet.

Rücksendeangabe und Anschrift stehen in der Mitte des Fensters, wenn der Brief unten im Umschlag liegt. Rutscht er nach oben, verschwindet höchstens die Rücksendeangabe, die Anschrift bleibt lesbar. Sie darf auch fünf Zeilen haben wie hier: Datum, Betreff und Text bleiben, wo sie bei drei Zeilen stehen.
