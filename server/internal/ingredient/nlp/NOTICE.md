# Third-party data and code

This package ports the English parser of
[ingredient-parser-nlp](https://github.com/strangetom/ingredient-parser)
2.10.0 to Go. The model, the ingredient tag dictionary, the word lists and
the golden sentences come from that project.

> MIT License
>
> Copyright (c) 2021 Tom Strange

The part of speech tagger's weights are NLTK's English averaged perceptron
tagger (`averaged_perceptron_tagger_eng`), MIT License, from
[textblob-aptagger](https://github.com/sloria/textblob-aptagger).

Most golden sentences come from the library's `nyt` data set, which it
derived from the New York Times'
[ingredient-phrase-tagger](https://github.com/nytimes/ingredient-phrase-tagger)
(Apache License 2.0).

The MIT License text: Permission is hereby granted, free of charge, to any
person obtaining a copy of this software and associated documentation files
(the "Software"), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish,
distribute, sublicense, and/or sell copies of the Software, and to permit
persons to whom the Software is furnished to do so, subject to the
following conditions: The above copyright notice and this permission notice
shall be included in all copies or substantial portions of the Software.
THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
DEALINGS IN THE SOFTWARE.
