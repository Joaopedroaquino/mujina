<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img alt="mujina, um texugo de quimono, sem olhos" src="docs/assets/logo-light.svg" width="420">
  </picture>
</p>

<p align="center"><b>Parece com seus usuários. Não tem rosto.</b></p>

<p align="center">Uma cópia pequena do seu Postgres, sem ninguém dentro. <a href="README.md">English</a></p>

---

Você precisa de dados reais para trabalhar, e não deveria ter acesso a eles. Então as pessoas copiam a produção para o notebook, ou trabalham com dez linhas inventadas.

O Mujina é um comando, e não há nada para configurar:

```bash
mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/loja
```

Estes são os mesmos clientes, antes e depois:

```
  id   |      name       |              email               |      phone       | birth_date | plan
-------+-----------------+----------------------------------+------------------+------------+------
 40000 | Caio Lima       | caio.lima40000@example.com       | +55 11 955416845 | 1963-07-01 | pro
 39997 | Marina Teixeira | marina.teixeira39997@example.com | +55 11 935515619 | 1958-03-29 | free

 40000 | Viau Weka       | qaei.vasi32296@uqoqbma.zzz       | +23 13 508401413 | 1963-05-12 | pro
 39997 | Liseva Diahoima | jilopo.maumuita56860@ututlki.zzz | +43 16 797918380 | 1958-03-23 | free
```

Os pedidos continuam sendo deles. As tabelas, os índices e as restrições são os mesmos. Os 64 MB viraram 9.

**O que o Mujina não reconhece como inofensivo, ele esconde.** Outras ferramentas pedem a lista do que é pessoal, e a coluna que você esquece é a que vaza. Aqui, a coluna esquecida só fica sem graça.

## Experimente sem ter um banco

Com Docker e Go, isto copia uma loja inventada e mostra os dois lados:

```bash
git clone https://github.com/Joaopedroaquino/mujina && cd mujina && make demo
```

## Instalação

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

## Ajude

A melhor ajuda é uma coluna em que o Mujina errou. [Uma linha em um arquivo](internal/judge/testdata/columns.txt) basta, e ninguém mais precisa encontrar o mesmo erro. O [CONTRIBUTING.md](CONTRIBUTING.md) explica, e você pode escrever em português.

## O nome

_Mujina_ é o texugo japonês. Em uma história que Lafcadio Hearn registrou em 1904, ele toma a forma de uma pessoa bem vestida, com tudo no lugar, menos o rosto.

[Apache 2.0](LICENSE)
