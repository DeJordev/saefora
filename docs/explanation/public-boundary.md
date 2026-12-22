# Límite entre código público e planificación privada

[English](../en/explanation/public-boundary.md)

Este repositorio publica código, contratos executables e documentación do comportamento xa implementado. As decisións de deseño explícanse aquí con prosa propia, sen copiar identificadores nin ficheiros da planificación privada: calquera afirmación pública debe poder comprobarse no código actual.

`make check-boundary` busca nomes de ficheiro rastrexados e contidos que expoñan material privado ou credenciais. `make check-docs` valida ligazóns relativas e comproba que os diagramas ERD coinciden coas táboas das migracións. Ambos forman parte de `make check`, aínda que a revisión humana segue facendo falta para o que os scripts non entenden.

O [mapa de Make e gates](../reference/make-and-quality.md) detalla que verifica cada target.
