# Fern Map: the source of the sharp photos

Fern Map is an Android application in `examples/android/map`. Its satellite view gets sharp photos from Esri.
Esri asks for an API key with each photo. This module gives the key to the application.

The key is not in the source and not in the application package. You can change it without a new package.
Each person who uses the application can read the key, because the phone asks Esri for the photos directly.
Give the key only the privilege for basemaps.

This document is the source program. Fern expands the named sections in `<<*>>` before compilation.
The HTML source view links each section and each local import.

```fern
<<*>>=
<<Imports>>
<<Describe the photos>>
<<Answer the application>>
```

## Imports

```fern
<<Imports>>=
// The TileJSON of the sharp photos for the Fern Map application.
import "std/http";
import "std/json";
import "std/string";
import "std/url";
```

## Describe the photos

The answer is a TileJSON document. Esri puts the row of a tile before its column.
Each picture has 256 by 256 pixels.

Esri has a grey picture for a place with no photo. The parameter `blankTile=false` selects the HTTP status 404 instead.
The application then uses the photo of the level above.

Esri requires its name and the names of its sources on the map. The application shows `attribution`.

```fern
<<Describe the photos>>=
const PHOTOS: string = "https://ibasemaps-api.arcgis.com/arcgis/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}?blankTile=false&token=";

const ATTRIBUTION: string = "Powered by Esri. Sources: Esri, Vantor, Earthstar Geographics, and the GIS User Community";

@derive(json.Json)
struct TileJson { tilejson: string, name: string, tiles: string[], attribution: string }
```

## Answer the application

A server with no key answers with the HTTP status 404. The application then shows only its other photos, and asks again after an hour.
The application keeps the answer for one day.

A proxy can keep the answer for five minutes. A new key thus comes to the applications soon after the server starts again.

```fern
<<Answer the application>>=
pub function photos(key: string): HttpResponse {
  let clean = key.trim();
  if clean == "" {
    return http.text(404, "This server has no key for the photos.").with_header("Cache-Control", "no-store");
  }
  let answer = TileJson { tilejson: "3.0.0", name: "World Imagery", tiles: [PHOTOS + url.encode(clean)], attribution: ATTRIBUTION };
  http.json_of(answer).with_header("Cache-Control", "public, max-age=300")
}
```
