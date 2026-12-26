<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img alt="mujina, um texugo de quimono, sem olhos" src="docs/assets/logo-light.svg" width="420">
  </picture>
</p>

<p align="center"><b>Parece com seus usuários. Não tem rosto.</b></p>

<p align="center">Uma cópia pequena e mascarada do seu PostgreSQL, para desenvolvimento, testes e homologação.<br><a href="README.md">English</a></p>

<p align="center">
  <a href="https://github.com/Joaopedroaquino/mujina/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/Joaopedroaquino/mujina/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/Joaopedroaquino/mujina/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/Joaopedroaquino/mujina?color=E8452C"></a>
  <a href="https://pkg.go.dev/github.com/Joaopedroaquino/mujina"><img alt="Go reference" src="https://pkg.go.dev/badge/github.com/Joaopedroaquino/mujina.svg"></a>
  <a href="LICENSE"><img alt="Apache 2.0" src="https://img.shields.io/badge/license-Apache_2.0-15171B"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo-dark.svg">
    <img alt="Os últimos clientes de uma loja, um comando do mujina, e os mesmos clientes na cópia, com outros nomes, e-mails e telefones" src="docs/assets/demo-light.svg" width="826">
  </picture>
</p>

Você precisa de dados reais para trabalhar, e não deveria ter acesso a eles. Então as pessoas copiam a produção para o notebook, ou trabalham com dez linhas inventadas.

O Mujina é um comando, e não há nada para configurar:

```bash
mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/loja
```

Cada nome, e-mail e telefone vira outro com a mesma forma. Os pedidos continuam sendo dos mesmos clientes. As tabelas, os índices e as restrições são os mesmos. Na imagem, 64 MB viraram 9.

**O que o Mujina não reconhece como inofensivo, ele esconde.** Outras ferramentas pedem a lista do que é pessoal, e a coluna que você esquece é a que vaza. Aqui, a coluna esquecida só fica sem graça.

## Experimente sem ter um banco

Com Docker e Go, isto copia uma loja inventada e mostra os dois lados:

```bash
git clone https://github.com/Joaopedroaquino/mujina && cd mujina && make demo
```

## Instalação

No macOS e no Linux, isto deixa o `mujina` mais novo na pasta atual:

```bash
curl -L "https://github.com/Joaopedroaquino/mujina/releases/latest/download/mujina_$(uname -s)_$(uname -m).tar.gz" | tar xz mujina
```

Para Windows, baixe das [versões](https://github.com/Joaopedroaquino/mujina/releases/latest). Com Go:

```bash
go install github.com/Joaopedroaquino/mujina/cmd/mujina@latest
```

Ele também precisa do `pg_dump`, da versão do seu servidor ou mais novo. Quando não há nenhum, usa o do Docker. Os testes rodam no Postgres 14, 16 e 18.

## Veja antes de copiar

```bash
mujina look "$PRODUCTION_URL"
```

Ele diz o que aconteceria com cada coluna, e por quê. Não muda nada. Depois de uma cópia, o relatório mostra o que ainda dá para ler, porque é isso que você precisa conferir.

Se você não concorda com uma coluna, diga. Escreva em `mujina.rules`, e o time todo passa a concordar com você:

```
keep orders.notes      # só a cozinha escreve aqui
hide products.sku      # tem o nome do fornecedor
```

## Um cliente, para achar um bug

```bash
mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/shop --only customers.id=42
```

A cópia começa nesse cliente. Ela leva os pedidos que apontam para ele, os itens que apontam para esses pedidos e os produtos de que eles precisam. E para aí, então os pedidos dos outros ficam onde estão. Na loja da demonstração, com 40 mil clientes, isso dá 16 linhas.

- **Ele segue chaves estrangeiras.** Quando nenhuma liga uma tabela ao cliente, as últimas linhas dela vêm como sempre, e o relatório avisa.
- **`--rows` continua sendo o limite de cada tabela.** O relatório diz onde havia mais.
- **Você sabe quem é o cliente 42.** O nome fica escondido, mas as datas e os status são de alguém que você escolheu. Não compartilhe essa cópia.

Aceita outras colunas também, como em `--only orders.id=7`, e mais de uma. Quando uma chave estrangeira não tem índice, o Postgres lê aquela tabela inteira para achar as linhas.

## Como funciona

1. **Ele lê, em uma transação que não pode escrever.** A cópia é de um único momento. Ninguém precisa parar de trabalhar.
2. **Ele decide sobre cada coluna**, pelo nome, pelo tipo, pelas chaves e por uma olhada nos valores. As perguntas têm ordem, e a última resposta é sempre esconder.
3. **Ele pega as últimas 1.000 linhas de cada tabela, e toda linha para a qual elas apontam.** Nada aponta para uma linha que ficou para trás.
4. **Ele troca cada valor por outro com a mesma forma.** O mesmo valor sempre vira o mesmo, em todas as tabelas. Os e-mails terminam em `.zzz`, que não existe, e assim um teste nunca escreve para um estranho.
5. **Ele constrói o banco novo**, com as chaves, os índices e os gatilhos.

Um banco de 703 MB de uma companhia aérea vira 9 MB em cerca de 4 segundos, em um notebook.

## Ele não consegue estragar a produção

- Toda leitura acontece em uma transação somente de leitura, que desiste de uma trava depois de 5 segundos.
- A cópia só vai para um banco que não existe, ou que está vazio. Se você trocar os dois endereços sem querer, ele para.
- `--replace` só apaga um banco que o Mujina fez.
- Quando algo falha, não sobra meia cópia. Se não der para apagar, o Mujina avisa.

## O que ele não faz

**A cópia não é anônima.** Os ids e as datas dos acontecimentos ficam, então quem vê a produção consegue descobrir quem é quem. O tamanho de um nome também fica. Ela serve para o seu notebook e para os seus testes. Não serve para publicar, e não é a anonimização de que a LGPD fala. O [SECURITY.md](SECURITY.md) diz exatamente o que fica.

**Ele lê os nomes das colunas em português, inglês, espanhol e francês.** Em outra língua, o texto que ele não conhece continua escondido, mas um salário que é um número pequeno, ou que se repete muito, fica legível. O relatório mostra, e uma linha no `mujina.rules` esconde.

## Ajude

A melhor ajuda é uma coluna em que o Mujina errou. [Uma linha em um arquivo](internal/judge/testdata/columns.txt) basta, e ninguém mais precisa encontrar o mesmo erro. O [CONTRIBUTING.md](CONTRIBUTING.md) explica, e você pode escrever em português.

## O nome

_Mujina_ é o texugo japonês. Em uma história que Lafcadio Hearn registrou em 1904, ele toma a forma de uma pessoa bem vestida, com tudo no lugar, menos o rosto.

[Apache 2.0](LICENSE)
