# Límite entre código público e planificación privada

Este repositorio publica código, contratos executables e documentación do
comportamento xa implementado. As razóns de deseño descríbense de novo aquí,
sen trasladar identificadores nin ficheiros de planificación interna. Unha
explicación pública debe poder verificarse no código actual.

`make check-boundary` revisa nomes rastrexados e contido para detectar material
privado ou credenciais. `make check-docs` comproba ligazóns locais e que as
entidades dos diagramas ERD coincidan coas táboas das migracións. Os dous
controis forman parte de `make check`; a revisión humana segue sendo necesaria
para as afirmacións que os scripts non poden interpretar.

O [mapa dos gates](../reference/make-and-quality.md) indica que comproba cada
orde.
