`service` trusts each sub-config to validate itself, which only works if every config package behaves the same way when handed nothing. `internal/configroster` holds the tests whose subject is every config subpackage at once:

- `TestZeroValueConfigIsDecisive`: a zero-valued config either defaults into validity or says which field it needs.
- `TestSelectedProviderMustBeConfigured` and its counterpart: a config naming a provider must carry that provider's block, and the blocks of providers it did not select are not enforced.
- This test, which keeps the first one from being a list. It walks the directories and requires every config subpackage to be named by a case in the zero-value roster.

The comment gives the history that motivated it: the roster's own "adding a config subpackage means adding a line here" was true and enforced by nothing, and by the time anyone checked it named fourteen of twenty-five. The eleven it had lost were the newest ones.

It is the same reading as [the previous step](docent:step/roster-fields), and the comment says so: both rosters this module keeps about its config packages are checked against the directories.

The package has no production code. Its `doc.go` explains the location: these tests import roughly fifty config subpackages from both tiers, and the helpers they are about (`cfgnorm`) went to primitives-go, which cannot import this module even from a test file. A test whose subject is the whole tree is a composition-root test wherever its helpers live.
