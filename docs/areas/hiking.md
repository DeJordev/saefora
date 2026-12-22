# Área: valoración do sendeirismo

[English](../en/areas/hiking.md)

A política `hiking-v1` valora as condicións previstas en cada xanela candidata en todos os puntos de avaliación. Explica a categoría, as ausencias e os avisos informativos, pero nunca certifica que unha ruta sexa segura.

## Documentos

| Tipo | Documento |
|---|---|
| Explicación | [Valoración das condicións para o sendeirismo](../explanation/hiking-evaluation.md) |
| Referencia | [Liña de comandos](../reference/cli.md), [glosario](../reference/glossary.md), [mapa de paquetes](../reference/packages.md) |

## Código

- [`internal/hiking`](../../internal/hiking): petición, entrada de predición e resultado.
- [`internal/hiking/windows`](../../internal/hiking/windows): núcleo puro da política `hiking-v1`.
- [`internal/hiking/targeteval`](../../internal/hiking/targeteval): caso de uso das revisións monitorizadas; le a execución promovida desde [`internal/forecast/reads`](../../internal/forecast/reads).
- [`internal/hiking/pointeval`](../../internal/hiking/pointeval): caso de uso dunha coordenada puntual; valora o centro da cela devolto pola consulta.
- [`internal/hiking/adminapp`](../../internal/hiking/adminapp): diagnóstico administrativo das revisións monitorizadas e das coordenadas puntuais.

Volver á [documentación](../README.md).
