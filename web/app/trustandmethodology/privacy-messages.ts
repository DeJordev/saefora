/** Static privacy and terms entries, by language. */
export const privacyPaths = {
  gl: '/privacidade-e-condicions/',
  es: '/es/privacidad-y-condiciones/',
  en: '/en/privacy-and-terms/',
  fr: '/fr/confidentialite-et-conditions/',
  de: '/de/datenschutz-und-bedingungen/',
} as const

/** Editorial account of the consultation data flows and service limits. */
export const privacyMessages = {
  gl: {
    title: 'Privacidade e condicións',
    description: 'Como trata Sae Fora os datos das túas consultas e en que condicións se ofrece o servizo.',
    sections: [
      {
        heading: 'Buscar unha localización',
        paragraphs: [
          'A API de Sae Fora recibe o texto da busca e envíallo a CartoCiudad. Cando cómpre comprobar un candidato do Nomenclátor Xeográfico Básico de España (NGBE), o NGBE do IGN recibe o identificador dese candidato. Ao escolleres un resultado, a API consulta CartoCiudad ou o NGBE con ese identificador para obter a coordenada. Sae Fora non garda o texto buscado nin os identificadores.',
        ],
      },
      {
        heading: 'Confirmar unha coordenada',
        paragraphs: [
          'Ao confirmar o punto, a API recibe a coordenada exacta e a duración que escolliches. Se precisa pedir a predición a MeteoSIX, usa o centro da cela de 500 m na que cae ese punto. Non reenviamos as cabeceiras da túa petición aos provedores.',
          'A caché de Sae Fora pode gardar a cela, o seu centro, os puntos efectivos da fonte e a resposta de MeteoSIX asociados á predición dese modelo para reutilizar os datos se outra persoa consulta a mesma cela. A coordenada exacta pode aparecer na resposta da API, que se serve sen caché HTTP. Sae Fora non garda esa coordenada na base de datos nin engade a consulta puntual ao arquivo.',
        ],
      },
      {
        heading: 'Ver o mapa',
        paragraphs: [
          'Ao abrir unha páxina con mapa, e cada vez que o moves ou fas zoom, o navegador pídelle ao IGN os recursos e as teselas da zona visible. Esas peticións van directamente ao IGN, que recibe, coma calquera servidor web, o teu enderezo de rede e os datos técnicos da petición, pero non envían a páxina de procedencia nin as cookies de Sae Fora. Sae Fora non garda que zona miras.',
        ],
      },
      {
        heading: 'Buscar a estación máis próxima',
        paragraphs: [
          'Nas observacións históricas, «Estación máis próxima» pide a túa posición só ao premelo, e o navegador pode pedirche permiso. A posición úsase só no navegador para escoller a estación máis próxima con datos arquivados; Sae Fora non a garda nin a envía a ningún servidor. Despois, coma en calquera consulta do histórico, a API recibe o identificador da estación e a data.',
        ],
      },
      {
        heading: 'Compartir unha ligazón',
        paragraphs: [
          'Ao copiar a ligazón, compartes a coordenada confirmada, a duración e, se hai un día aberto, a súa data. Van no fragmento (o texto que segue ao signo #). Copiar a ligazón non envía eses datos a Sae Fora, e o navegador non o envía ao pedir a páxina nin na cabeceira de procedencia. Ollo: quen reciba a ligazón si pode ler o fragmento. Ao abrila con JavaScript, a páxina le o fragmento e consulta a API coa coordenada e a duración.',
        ],
      },
      {
        heading: 'Rexistros e provedores',
        paragraphs: [
          'Os rexistros da aplicación non inclúen o texto buscado, a coordenada exacta nin datos persoais. O almacenamento local só garda a preferencia visual de tema (claro ou escuro) se a cambias; ningunha consulta, coordenada nin busca queda gardada no navegador nin se envía telemetría. Comprobámolo en probas locais; os rexistros e a configuración do despregamento quedan fóra desa comprobación. Cada provedor recibe só os datos indicados arriba e Sae Fora non comprobou canto tempo os conserva.',
        ],
      },
      {
        heading: 'Condicións do servizo',
        paragraphs: [
          'Sae Fora ofrécese segundo os medios dispoñibles, sen garantía de dispoñibilidade. As valoracións interpretan a predición para o sendeirismo: unha xanela favorable non garante o tempo, a seguridade da saída nin que un acceso estea aberto.',
          'Cada ficha indica de onde sae a ruta. Unha ruta sincronizada vén dunha fonte externa e publícase tras as validacións do catálogo, sen revisión individual; unha ruta manual si pasa por revisión editorial. Mira na ficha os créditos e os límites de cada trazado.',
        ],
      },
    ],
  },
  es: {
    title: 'Privacidad y condiciones',
    description: 'Cómo trata Sae Fora los datos de tus consultas y en qué condiciones se ofrece el servicio.',
    sections: [
      {
        heading: 'Buscar una localización',
        paragraphs: [
          'La API de Sae Fora recibe el texto de la búsqueda y se lo envía a CartoCiudad. Cuando hace falta comprobar un candidato del Nomenclátor Geográfico Básico de España (NGBE), el NGBE del IGN recibe el identificador de ese candidato. Al elegir un resultado, la API consulta CartoCiudad o el NGBE con ese identificador para obtener la coordenada. Sae Fora no guarda el texto buscado ni los identificadores.',
        ],
      },
      {
        heading: 'Confirmar una coordenada',
        paragraphs: [
          'Al confirmar el punto, la API recibe la coordenada exacta y la duración que elegiste. Si necesita pedir la predicción a MeteoSIX, usa el centro de la celda de 500 m en la que cae ese punto. No reenviamos las cabeceras de tu petición a los proveedores.',
          'La caché de Sae Fora puede guardar la celda, su centro, los puntos efectivos de la fuente y la respuesta de MeteoSIX asociados a la predicción de ese modelo para reutilizar los datos si otra persona consulta la misma celda. La coordenada exacta puede aparecer en la respuesta de la API, que se sirve sin caché HTTP. Sae Fora no guarda esa coordenada en la base de datos ni añade la consulta puntual al archivo.',
        ],
      },
      {
        heading: 'Ver el mapa',
        paragraphs: [
          'Al abrir una página con mapa, y cada vez que lo mueves o haces zoom, el navegador pide al IGN los recursos y las teselas de la zona visible. Esas peticiones van directamente al IGN, que recibe, como cualquier servidor web, tu dirección de red y los datos técnicos de la petición, pero no envían la página de procedencia ni las cookies de Sae Fora. Sae Fora no guarda qué zona miras.',
        ],
      },
      {
        heading: 'Buscar la estación más cercana',
        paragraphs: [
          'En las observaciones históricas, «Estación más cercana» pide tu posición solo al pulsarlo, y el navegador puede pedirte permiso. La posición se usa solo en el navegador para elegir la estación más cercana con datos archivados; Sae Fora no la guarda ni la envía a ningún servidor. Después, como en cualquier consulta del histórico, la API recibe el identificador de la estación y la fecha.',
        ],
      },
      {
        heading: 'Compartir un enlace',
        paragraphs: [
          'Al copiar el enlace, compartes la coordenada confirmada, la duración y, si hay un día abierto, su fecha. Van en el fragmento (el texto que sigue al signo #). Copiar el enlace no envía esos datos a Sae Fora, y el navegador no lo envía al pedir la página ni en la cabecera de procedencia. Ojo: quien reciba el enlace sí puede leer el fragmento. Al abrirlo con JavaScript, la página lee el fragmento y consulta a la API con la coordenada y la duración.',
        ],
      },
      {
        heading: 'Registros y proveedores',
        paragraphs: [
          'Los registros de la aplicación no incluyen el texto buscado, la coordenada exacta ni datos personales. El almacenamiento local solo guarda la preferencia visual de tema (claro u oscuro) si la cambias; ninguna consulta, coordenada ni búsqueda queda guardada en el navegador ni se envía telemetría. Lo comprobamos en pruebas locales; los registros y la configuración del despliegue quedan fuera de esa comprobación. Cada proveedor recibe solo los datos indicados arriba y Sae Fora no ha comprobado cuánto tiempo los conserva.',
        ],
      },
      {
        heading: 'Condiciones del servicio',
        paragraphs: [
          'Sae Fora se ofrece según los medios disponibles, sin garantía de disponibilidad. Las valoraciones interpretan la predicción para el senderismo: una ventana favorable no garantiza el tiempo, la seguridad de la salida ni que un acceso esté abierto.',
          'Cada ficha indica de dónde sale la ruta. Una ruta sincronizada viene de una fuente externa y se publica tras las validaciones del catálogo, sin revisión individual; una ruta manual sí pasa por revisión editorial. Mira en la ficha los créditos y los límites de cada trazado.',
        ],
      },
    ],
  },
  en: {
    title: 'Privacy and terms',
    description: 'How Sae Fora handles the data in your queries and the terms under which the service is offered.',
    sections: [
      {
        heading: 'Searching for a location',
        paragraphs: [
          'The Sae Fora API receives the search text and sends it to CartoCiudad. When a candidate from the Spanish Basic Geographic Gazetteer (NGBE) needs checking, the IGN’s NGBE receives that candidate’s identifier. When you choose a result, the API queries CartoCiudad or the NGBE with that identifier to obtain the coordinate. Sae Fora does not store the search text or the identifiers.',
        ],
      },
      {
        heading: 'Confirming a coordinate',
        paragraphs: [
          'When you confirm the point, the API receives the exact coordinate and the duration you chose. If it needs to request the forecast from MeteoSIX, it uses the centre of the 500 m cell the point falls in. We do not forward your request headers to the providers.',
          'Sae Fora’s cache may store the cell, its centre, the source’s effective points and the MeteoSIX response associated with that model forecast, so the data can be reused if someone else queries the same cell. The exact coordinate may appear in the API response, which is served without HTTP caching. Sae Fora does not store that coordinate in the database or add the one-off query to the archive.',
        ],
      },
      {
        heading: 'Viewing the map',
        paragraphs: [
          'When you open a page with a map, and every time you move or zoom it, the browser requests resources and tiles for the visible area from the IGN. Those requests go directly to the IGN which, like any web server, receives your network address and the technical details of the request, but they do not send the referring page or Sae Fora cookies. Sae Fora does not store which area you look at.',
        ],
      },
      {
        heading: 'Finding the nearest station',
        paragraphs: [
          'In past observations, “Nearest station” asks for your position only when you press it, and the browser may ask for your permission. The position is used only in the browser to choose the nearest station with archived data; Sae Fora does not store it or send it to any server. Afterwards, as with any history query, the API receives the station identifier and the date.',
        ],
      },
      {
        heading: 'Sharing a link',
        paragraphs: [
          'When you copy the link, you share the confirmed coordinate, the duration and, if a day is open, its date. They travel in the fragment (the text after the # sign). Copying the link does not send that data to Sae Fora, and the browser does not send it when requesting the page or in the referrer header. Note that whoever receives the link can read the fragment. When it is opened with JavaScript, the page reads the fragment and queries the API with the coordinate and the duration.',
        ],
      },
      {
        heading: 'Logs and providers',
        paragraphs: [
          'Application logs do not include the search text, the exact coordinate or personal data. Local storage only keeps the visual theme preference (light or dark) if you change it; no query, coordinate or search is stored in the browser, and no telemetry is sent. We checked this in local tests; deployment logs and configuration are outside that check. Each provider receives only the data listed above, and Sae Fora has not checked how long they keep it.',
        ],
      },
      {
        heading: 'Terms of service',
        paragraphs: [
          'Sae Fora is offered as available, with no guarantee of availability. The assessments interpret the forecast for hiking: a favourable window does not guarantee the weather, that your outing will be safe or that access is open.',
          'Each route page states where the route comes from. A synced route comes from an external source and is published after the catalogue’s validations, without individual review; a manual route does go through editorial review. See the route page for the credits and limits of each track.',
        ],
      },
    ],
  },
  fr: {
    title: 'Confidentialité et conditions',
    description: 'Comment Sae Fora traite les données de vos consultations et à quelles conditions le service est proposé.',
    sections: [
      {
        heading: 'Rechercher un lieu',
        paragraphs: [
          'L’API de Sae Fora reçoit le texte de la recherche et le transmet à CartoCiudad. Lorsqu’il faut vérifier un candidat du Nomenclátor Geográfico Básico de España (NGBE), le NGBE de l’IGN reçoit l’identifiant de ce candidat. Quand vous choisissez un résultat, l’API consulte CartoCiudad ou le NGBE avec cet identifiant pour obtenir la coordonnée. Sae Fora ne conserve ni le texte recherché ni les identifiants.',
        ],
      },
      {
        heading: 'Confirmer une coordonnée',
        paragraphs: [
          'Quand vous confirmez le point, l’API reçoit la coordonnée exacte et la durée choisie. Si elle doit demander la prévision à MeteoSIX, elle utilise le centre de la cellule de 500 m dans laquelle tombe ce point. Nous ne transmettons pas les en-têtes de votre requête aux fournisseurs.',
          'Le cache de Sae Fora peut conserver la cellule, son centre, les points effectifs de la source et la réponse de MeteoSIX associés à la prévision de ce modèle, afin de réutiliser les données si une autre personne consulte la même cellule. La coordonnée exacte peut figurer dans la réponse de l’API, servie sans cache HTTP. Sae Fora n’enregistre pas cette coordonnée dans la base de données et n’ajoute pas la consultation ponctuelle à l’archive.',
        ],
      },
      {
        heading: 'Voir la carte',
        paragraphs: [
          'Quand vous ouvrez une page avec une carte, et chaque fois que vous la déplacez ou zoomez, le navigateur demande à l’IGN les ressources et les tuiles de la zone visible. Ces requêtes vont directement à l’IGN, qui reçoit, comme tout serveur web, votre adresse réseau et les données techniques de la requête, mais elles n’envoient ni la page de provenance ni les cookies de Sae Fora. Sae Fora ne conserve pas la zone que vous regardez.',
        ],
      },
      {
        heading: 'Trouver la station la plus proche',
        paragraphs: [
          'Dans les observations passées, « Station la plus proche » ne demande votre position que lorsque vous appuyez dessus, et le navigateur peut vous demander l’autorisation. La position sert uniquement dans le navigateur à choisir la station la plus proche disposant de données archivées ; Sae Fora ne la conserve pas et ne l’envoie à aucun serveur. Ensuite, comme pour toute consultation de l’historique, l’API reçoit l’identifiant de la station et la date.',
        ],
      },
      {
        heading: 'Partager un lien',
        paragraphs: [
          'En copiant le lien, vous partagez la coordonnée confirmée, la durée et, si un jour est ouvert, sa date. Elles se trouvent dans le fragment (le texte qui suit le signe #). Copier le lien n’envoie pas ces données à Sae Fora, et le navigateur ne les envoie ni en demandant la page ni dans l’en-tête de provenance. Attention : la personne qui reçoit le lien peut lire le fragment. À son ouverture avec JavaScript, la page lit le fragment et interroge l’API avec la coordonnée et la durée.',
        ],
      },
      {
        heading: 'Journaux et fournisseurs',
        paragraphs: [
          'Les journaux de l’application ne contiennent ni le texte recherché, ni la coordonnée exacte, ni de données personnelles. Le stockage local ne garde que la préférence de thème (clair ou sombre) si vous la modifiez ; aucune consultation, coordonnée ou recherche n’est conservée dans le navigateur et aucune télémétrie n’est envoyée. Nous l’avons vérifié lors d’essais locaux ; les journaux et la configuration du déploiement restent hors de cette vérification. Chaque fournisseur ne reçoit que les données indiquées ci-dessus, et Sae Fora n’a pas vérifié combien de temps il les conserve.',
        ],
      },
      {
        heading: 'Conditions du service',
        paragraphs: [
          'Sae Fora est proposé selon les moyens disponibles, sans garantie de disponibilité. Les évaluations interprètent la prévision pour la randonnée : une fenêtre favorable ne garantit ni le temps, ni la sécurité de la sortie, ni qu’un accès soit ouvert.',
          'Chaque fiche indique d’où vient l’itinéraire. Un itinéraire synchronisé provient d’une source externe et est publié après les validations du catalogue, sans relecture individuelle ; un itinéraire manuel passe, lui, par une relecture éditoriale. Consultez sur la fiche les crédits et les limites de chaque tracé.',
        ],
      },
    ],
  },
  de: {
    title: 'Datenschutz und Bedingungen',
    description: 'Wie Sae Fora die Daten deiner Abfragen verarbeitet und zu welchen Bedingungen der Dienst angeboten wird.',
    sections: [
      {
        heading: 'Einen Ort suchen',
        paragraphs: [
          'Die API von Sae Fora erhält den Suchtext und sendet ihn an CartoCiudad. Muss ein Treffer aus dem Nomenclátor Geográfico Básico de España (NGBE) geprüft werden, erhält das NGBE des IGN die Kennung dieses Treffers. Wählst du ein Ergebnis, fragt die API CartoCiudad oder das NGBE mit dieser Kennung ab, um die Koordinate zu erhalten. Sae Fora speichert weder den Suchtext noch die Kennungen.',
        ],
      },
      {
        heading: 'Eine Koordinate bestätigen',
        paragraphs: [
          'Wenn du den Punkt bestätigst, erhält die API die genaue Koordinate und die gewählte Dauer. Muss sie die Vorhersage bei MeteoSIX anfordern, verwendet sie die Mitte der 500-m-Zelle, in der der Punkt liegt. Die Kopfzeilen deiner Anfrage leiten wir nicht an die Anbieter weiter.',
          'Der Cache von Sae Fora kann die Zelle, ihre Mitte, die tatsächlich verwendeten Punkte der Quelle und die zu dieser Modellvorhersage gehörende Antwort von MeteoSIX speichern, um die Daten wiederzuverwenden, wenn jemand anderes dieselbe Zelle abfragt. Die genaue Koordinate kann in der Antwort der API stehen, die ohne HTTP-Cache ausgeliefert wird. Sae Fora speichert diese Koordinate nicht in der Datenbank und nimmt die einmalige Abfrage nicht ins Archiv auf.',
        ],
      },
      {
        heading: 'Die Karte ansehen',
        paragraphs: [
          'Wenn du eine Seite mit Karte öffnest und jedes Mal, wenn du sie verschiebst oder zoomst, fordert der Browser beim IGN die Ressourcen und Kacheln des sichtbaren Ausschnitts an. Diese Anfragen gehen direkt an das IGN, das wie jeder Webserver deine Netzwerkadresse und die technischen Daten der Anfrage erhält; die verweisende Seite und Cookies von Sae Fora werden dabei nicht gesendet. Sae Fora speichert nicht, welchen Ausschnitt du betrachtest.',
        ],
      },
      {
        heading: 'Die nächstgelegene Station suchen',
        paragraphs: [
          'Bei den früheren Beobachtungen fragt „Nächstgelegene Station“ deine Position erst beim Drücken ab, und der Browser kann dich um Erlaubnis bitten. Die Position wird nur im Browser verwendet, um die nächstgelegene Station mit archivierten Daten zu wählen; Sae Fora speichert sie nicht und sendet sie an keinen Server. Danach erhält die API, wie bei jeder Abfrage der Historie, die Kennung der Station und das Datum.',
        ],
      },
      {
        heading: 'Einen Link teilen',
        paragraphs: [
          'Wenn du den Link kopierst, teilst du die bestätigte Koordinate, die Dauer und, falls ein Tag geöffnet ist, sein Datum. Sie stehen im Fragment (dem Text nach dem Zeichen #). Das Kopieren des Links sendet diese Daten nicht an Sae Fora, und der Browser sendet sie weder beim Abruf der Seite noch in der Referrer-Kopfzeile. Beachte: Wer den Link erhält, kann das Fragment lesen. Wird er mit JavaScript geöffnet, liest die Seite das Fragment und fragt die API mit Koordinate und Dauer ab.',
        ],
      },
      {
        heading: 'Protokolle und Anbieter',
        paragraphs: [
          'Die Anwendungsprotokolle enthalten weder den Suchtext noch die genaue Koordinate noch personenbezogene Daten. Der lokale Speicher behält nur die Design-Einstellung (hell oder dunkel), wenn du sie änderst; keine Abfrage, Koordinate oder Suche wird im Browser gespeichert, und es wird keine Telemetrie gesendet. Geprüft haben wir das in lokalen Tests; Protokolle und Konfiguration der Bereitstellung fallen nicht unter diese Prüfung. Jeder Anbieter erhält nur die oben genannten Daten, und Sae Fora hat nicht geprüft, wie lange er sie aufbewahrt.',
        ],
      },
      {
        heading: 'Nutzungsbedingungen',
        paragraphs: [
          'Sae Fora wird im Rahmen der verfügbaren Mittel angeboten, ohne Verfügbarkeitsgarantie. Die Bewertungen deuten die Vorhersage für das Wandern: Ein günstiges Zeitfenster garantiert weder das Wetter noch eine sichere Tour noch, dass ein Zugang offen ist.',
          'Jede Routenseite nennt die Herkunft der Route. Eine synchronisierte Route stammt aus einer externen Quelle und wird nach den Prüfungen des Katalogs ohne Einzelprüfung veröffentlicht; eine manuelle Route durchläuft dagegen eine redaktionelle Prüfung. Quellenangaben und Grenzen jedes Verlaufs stehen auf der Routenseite.',
        ],
      },
    ],
  },
} as const
