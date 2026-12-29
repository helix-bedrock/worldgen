<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/header-dark.svg">
  <img src=".github/header-light.svg" alt="worldgen" height="140">
</picture>

Vanilla Minecraft: Bedrock Edition world generation in Go

[![Minecraft](https://img.shields.io/badge/minecraft-1.26.70-black)](https://helixbedrock.com/progress/)
[![License](https://img.shields.io/badge/license-noncommercial-orange)](LICENSE)
[![Discord](https://img.shields.io/discord/1568071670097518763?label=discord&logo=discord&logoColor=white&color=5865F2)](https://discord.gg/Fbmc69Gqr7)

</div>

The Overworld, the Nether and the End from a seed, built to match the official server block for block. Part of
[Helix](https://github.com/helix-bedrock/helix), but any Go server can use it.

```shell
go get github.com/helix-bedrock/worldgen
```

```go
gen, _ := overworld.NewOverworld(seed, reg, biomeIDs)
cache := overworld.NewTerrainCache(gen, 1024)

var c overworld.Chunk
cache.Generate(chunkX, chunkZ, &c) // safe from many goroutines
```

## More

- [Setup, customizing the world, speed and the state of every structure](docs/README.md)
- [What works and what is missing](STATUS.md)
- [Contributing](https://github.com/helix-bedrock/.github/blob/main/CONTRIBUTING.md) and [AI policy](https://github.com/helix-bedrock/.github/blob/main/AI_POLICY.md)

## License

Free for noncommercial use: run servers with it, even ones that make money, and sell your own plugins, but
never sell Helix itself. See [LICENSE](LICENSE), the [extra permissions](ADDITIONAL-PERMISSIONS.md) and
[NOTICE.md](NOTICE.md). Not an official Minecraft product; not approved by or associated with Mojang or
Microsoft.

Mojang's vanilla data it reads is in [helix-data](https://github.com/helix-bedrock/helix-data).
