"""Makes mealie-3.33-backup.zip, the backup that the import tests read.

The script fills an empty Mealie 3.33 through its API, asks it for a
backup, and stores the backup without its secrets. README.md in this
folder says how to run it. It needs only the Python standard library.

The two passwords are test values: Mealie's default for the first admin,
and one that this script gives to the second user. The Go tests sign in
with both.
"""

import io
import json
import os
import urllib.error
import urllib.parse
import urllib.request
import uuid
import zipfile

BASE = os.environ.get("MEALIE_URL", "http://localhost:9000")
HERE = os.path.dirname(os.path.abspath(__file__))
ADMIN = ("changeme@example.com", "MyPassword")
SECOND = ("anna@example.com", "fixture-password-2")
# Files of a backup that the tests must not have: the keys of the instance
# and the profile pictures.
LEAVE_OUT = ("data/.secret", "data/.session_secret", "data/users/")

token = None


def call(method, path, body=None, form=None, files=None, raw=False):
    """Sends one request to Mealie and returns the decoded JSON answer."""
    headers = {}
    data = None
    if token:
        headers["Authorization"] = "Bearer " + token
    if files is not None:
        boundary = uuid.uuid4().hex
        parts = []
        for key, value in (form or {}).items():
            parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode())
        for key, (name, content, kind) in files.items():
            head = f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"; filename="{name}"\r\n'
            head += f"Content-Type: {kind}\r\n\r\n"
            parts.append(head.encode() + content + b"\r\n")
        parts.append(f"--{boundary}--\r\n".encode())
        data = b"".join(parts)
        headers["Content-Type"] = "multipart/form-data; boundary=" + boundary
    elif form is not None:
        data = urllib.parse.urlencode(form).encode()
        headers["Content-Type"] = "application/x-www-form-urlencoded"
    elif body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(request) as response:
            answer = response.read()
    except urllib.error.HTTPError as error:
        raise SystemExit(f"{method} {path}: {error.code} {error.read()[:600]!r}") from error
    if raw:
        return answer
    return json.loads(answer) if answer else None


def sign_in(account):
    global token
    token = None
    token = call("POST", "/api/auth/token", form={"username": account[0], "password": account[1]})["access_token"]


def read(name):
    with open(os.path.join(HERE, "files", name), "rb") as file:
        return file.read()


def find(kind, name):
    """Returns the seeded food or unit with this name."""
    query = urllib.parse.urlencode({"search": name, "perPage": 50})
    for item in call("GET", f"/api/{kind}?{query}")["items"]:
        if item["name"].lower() == name.lower():
            return item
    raise SystemExit(f"Mealie has no {kind} with the name {name}")


def line(**fields):
    """Returns one ingredient line of a recipe."""
    base = {"quantity": 0, "unit": None, "food": None, "note": "", "title": None, "originalText": None}
    return {**base, "referenceId": str(uuid.uuid4()), **fields}


def step(text, title="", summary="", lines=()):
    return {
        "id": str(uuid.uuid4()),
        "title": title,
        "summary": summary,
        "text": text,
        "ingredientReferences": [{"referenceId": used["referenceId"]} for used in lines],
    }


def make_recipe(name, **fields):
    slug = call("POST", "/api/recipes", {"name": name})
    recipe = call("GET", "/api/recipes/" + slug)
    recipe.update(fields)
    slug = call("PUT", "/api/recipes/" + slug, recipe)["slug"]
    return call("GET", "/api/recipes/" + slug)


def fill():
    sign_in(ADMIN)
    me = call("GET", "/api/users/self")
    for kind in ("foods", "units"):
        call("POST", f"/api/groups/seeders/{kind}", {"locale": "en-US"})

    tags = {
        name: call("POST", "/api/organizers/tags", {"name": name}) for name in ("Quick", "Winter", "Crème de la crème")
    }
    categories = {name: call("POST", "/api/organizers/categories", {"name": name}) for name in ("Dinner", "Baking")}
    tools = {name: call("POST", "/api/organizers/tools", {"name": name}) for name in ("Dutch oven", "Whisk")}

    butter, flour, tomato, onion, salt = (
        find("foods", name) for name in ("butter", "flour", "tomato", "onion", "salt")
    )
    cup, tablespoon, gram = (find("units", name) for name in ("cup", "tablespoon", "gram"))
    margarine = call(
        "POST",
        "/api/foods",
        {
            "name": "margarine",
            "pluralName": "margarines",
            "description": "A spread",
            "aliases": [{"name": "oleo"}],
            "extras": {"aisle": "7"},
        },
    )
    smidgen = call(
        "POST",
        "/api/units",
        {
            "name": "smidgen",
            "pluralName": "smidgens",
            "abbreviation": "smg",
            "useAbbreviation": True,
            "fraction": False,
            "aliases": [{"name": "smidge"}],
        },
    )

    # Butter is on hand in the first household and has two substitutions.
    butter = call("GET", "/api/foods/" + butter["id"])
    butter["substitutions"] = [{"substituteFoodId": margarine["id"], "note": "for baking"}, {"note": "any neutral oil"}]
    butter["householdsWithIngredientFood"] = [me["householdSlug"]]
    call("PUT", "/api/foods/" + butter["id"], butter)

    stock = make_recipe(
        "Vegetable Stock",
        description="Base for soups.",
        recipeIngredient=[line(quantity=2, food=onion), line(note="water to cover")],
        recipeInstructions=[step("Simmer for one hour.")],
    )

    lines = [
        line(
            title="Soup",
            quantity=1.5,
            unit=cup,
            food=tomato,
            note="chopped",
            originalText="1 1/2 cups chopped tomatoes",
        ),
        line(
            quantity=2,
            unit=tablespoon,
            food=butter,
            substitutions=[{"substituteFoodId": margarine["id"], "note": "vegan"}, {"note": "olive oil"}],
        ),
        line(quantity=0, food=salt, note="to taste"),
        line(title="To serve", note="crusty bread"),
        line(quantity=0.5, referencedRecipe=stock),
    ]
    soup = make_recipe(
        "Tomato Soup",
        description="A **warm** bowl for cold days.",
        recipeServings=4,
        recipeYieldQuantity=1.5,
        recipeYield="litres",
        prepTime="15 minutes",
        performTime="45 minutes",
        totalTime="1 hour",
        orgURL="https://example.com/soup",
        recipeCategory=[categories["Dinner"]],
        tags=list(tags.values()),
        tools=[tools["Dutch oven"]],
        recipeIngredient=lines,
        recipeInstructions=[
            step("Melt the butter and soften the tomatoes.", title="Cook", summary="Soften", lines=lines[:2]),
            step("Add the stock. Season.", lines=[lines[2], lines[4]]),
        ],
        notes=[{"title": "Storage", "text": "Keeps 3 days in the fridge."}, {"title": "", "text": "Freezes well."}],
        nutrition={"calories": "250", "fatContent": "9", "proteinContent": "4.5", "sodiumContent": "300"},
        settings={
            "public": True,
            "showNutrition": True,
            "showAssets": True,
            "landscapeView": False,
            "disableComments": False,
            "locked": True,
        },
        extras={"source": "grandma", "rank": "1"},
    )
    address = f"/api/recipes/{soup['slug']}"
    call(
        "PUT",
        address + "/image",
        form={"extension": "jpg"},
        files={"image": ("soup.jpg", read("soup.jpg"), "image/jpeg")},
    )
    card = call(
        "POST",
        address + "/assets",
        form={"name": "Recipe card", "icon": "mdi-file-pdf-box", "extension": "pdf"},
        files={"file": ("card.pdf", read("card.pdf"), "application/pdf")},
    )
    photo = call(
        "POST",
        address + "/assets",
        form={"name": "step photo", "icon": "mdi-file-image", "extension": "png"},
        files={"file": ("step.png", read("step.png"), "image/png")},
    )
    # Mealie's editor puts an image into a step as this HTML tag.
    soup = call("GET", address)
    soup["assets"] = [card, photo]
    soup["recipeInstructions"][1]["text"] += (
        f'\n\n<img src="/api/media/recipes/{soup["id"]}/assets/{photo["fileName"]}" height="100%" width="100%"/>'
    )
    call("PUT", address, soup)

    bread = make_recipe(
        "Soda Bread",
        description="No yeast and no waiting.",
        totalTime="50 minutes",
        recipeCategory=[categories["Baking"]],
        tools=[tools["Whisk"]],
        recipeIngredient=[line(quantity=450, unit=gram, food=flour), line(quantity=1, unit=smidgen, food=salt)],
        recipeInstructions=[step("Mix, shape and bake.")],
    )

    call("POST", "/api/comments", {"recipeId": soup["id"], "text": "Lovely."})
    call("POST", f"/api/users/{me['id']}/ratings/{soup['slug']}", {"rating": 4.5, "isFavorite": True})
    call("POST", f"/api/users/{me['id']}/ratings/{bread['slug']}", {"rating": 3, "isFavorite": False})
    fill_household(me, soup, bread, tags, categories, butter, tomato, cup)

    # A second household with a user whose username has a space.
    household = call("POST", "/api/admin/households", {"name": "Neighbours", "groupId": me["groupId"]})
    call(
        "POST",
        "/api/admin/users",
        {
            "username": "Anna Maria",
            "fullName": "Anna Maria",
            "email": SECOND[0],
            "password": SECOND[1],
            "group": me["group"],
            "household": household["name"],
            "admin": False,
            "advanced": False,
            "canInvite": False,
            "canManage": False,
            "canOrganize": True,
        },
    )
    sign_in(SECOND)
    make_recipe("Äpple Pie", description="From the neighbours.", recipeIngredient=[line(quantity=3, note="apples")])
    # The same name as a cookbook of the first household, and no filter.
    call("POST", "/api/households/cookbooks", {"name": "Quick dinners", "position": 1})
    call("POST", "/api/households/mealplans", {"date": "2026-03-02", "entryType": "lunch", "title": "Soup next door"})
    call("POST", "/api/households/shopping/lists", {"name": "Market"})


def fill_household(me, soup, bread, tags, categories, butter, tomato, cup):
    """Adds what one household does with its recipes: the timeline, cookbooks, a meal plan and a shopping list."""
    # "I made this" writes an event with the name of the person in its
    # subject, and the last-made date of the recipe.
    made = "2026-03-01T18:30:00Z"
    call(
        "POST",
        "/api/recipes/timeline/events",
        {
            "recipeId": soup["id"],
            "subject": f"{me['fullName']} made this",
            "eventType": "comment",
            "eventMessage": "With extra basil.",
            "timestamp": made,
        },
    )
    call("PATCH", f"/api/recipes/{soup['slug']}/last-made", {"timestamp": made})
    # Mealie writes this event each day for the recipes of the meal plan.
    call(
        "POST",
        "/api/recipes/timeline/events",
        {
            "recipeId": soup["id"],
            "subject": f"recipe.made-this-for-dinner|{me['fullName']}",
            "eventType": "info",
            "timestamp": "2026-02-20T12:00:00Z",
        },
    )
    # An event with a subject of its own, which only the API can make.
    call(
        "POST",
        "/api/recipes/timeline/events",
        {
            "recipeId": soup["id"],
            "subject": "A new pot",
            "eventType": "info",
            "eventMessage": "It holds twice as much.",
            "timestamp": "2026-02-10T12:00:00Z",
        },
    )
    # A last-made date without an event.
    call("PATCH", f"/api/recipes/{bread['slug']}/last-made", {"timestamp": "2026-02-14T09:00:00Z"})

    quick, dinner = tags["Quick"]["id"], categories["Dinner"]["id"]
    for position, (name, query) in enumerate(
        (
            ("Quick dinners", f'tags.id IN ["{quick}"] AND recipe_category.id CONTAINS ALL ["{dinner}"]'),
            ("Not made lately", 'last_made <= "$NOW-30d"'),
            # The import has no field for the group of a recipe.
            ("Our group", f'group_id = "{me["groupId"]}"'),
        ),
        start=1,
    ):
        call(
            "POST",
            "/api/households/cookbooks",
            {"name": name, "description": f"{name}, from the test data.", "position": position, "queryFilterString": query},
        )

    plans = "/api/households/mealplans"
    call("POST", plans, {"date": "2026-03-02", "entryType": "dinner", "recipeId": soup["id"], "recipeScale": 2})
    call("POST", plans, {"date": "2026-03-02", "entryType": "dinner", "title": "Leftovers", "text": "From Sunday."})
    call("POST", plans, {"date": "2026-03-03", "entryType": "breakfast", "recipeId": bread["id"]})
    call("POST", plans, {"date": "2026-03-02", "endDate": "2026-03-08", "entryType": "snack", "title": "Fruit"})
    rules = plans + "/rules"
    call("POST", rules, {"day": "monday", "entryType": "dinner", "queryFilterString": f'tags.id IN ["{quick}"]'})
    call("POST", rules, {"day": "unset", "entryType": "unset", "queryFilterString": 'last_made <= "$NOW-14d"'})
    # A rule without a filter does nothing.
    call("POST", rules, {"day": "friday", "entryType": "lunch"})

    shop = call("POST", "/api/households/shopping/lists", {"name": "Weekly shop"})
    lists = "/api/households/shopping/lists/" + shop["id"]
    call("POST", lists + "/recipe", [{"recipeId": soup["id"], "recipeIncrementQuantity": 2}])
    items = "/api/households/shopping/items"
    call("POST", items, {"shoppingListId": shop["id"], "note": "paper towels", "quantity": 0, "position": 20})
    call(
        "POST",
        items,
        {
            "shoppingListId": shop["id"],
            "foodId": butter["id"],
            "unitId": cup["id"],
            "quantity": 2,
            "note": "unsalted",
            "checked": True,
            "position": 21,
        },
    )
    # An item with a label that is not the label of its food.
    other = next(label for label in call("GET", "/api/groups/labels?perPage=100")["items"] if label["name"] == "Beverages")
    call(
        "POST",
        items,
        {"shoppingListId": shop["id"], "foodId": tomato["id"], "labelId": other["id"], "quantity": 4, "position": 22},
    )
    # Mealie gives a list a place for each label. Put the last one first.
    settings = call("GET", lists)["labelSettings"]
    order = [settings[-1], *settings[:-1]]
    call(
        "PUT",
        lists + "/label-settings",
        [
            {"id": row["id"], "shoppingListId": shop["id"], "labelId": row["labelId"], "position": position}
            for position, row in enumerate(order)
        ],
    )


def backup():
    """Asks Mealie for a backup and stores it here without its secrets."""
    sign_in(ADMIN)
    call("POST", "/api/admin/backups")
    name = call("GET", "/api/admin/backups")["imports"][0]["name"]
    file_token = call("GET", "/api/admin/backups/" + urllib.parse.quote(name))["fileToken"]
    original = call("GET", "/api/utils/download?" + urllib.parse.urlencode({"token": file_token}), raw=True)
    target = os.path.join(HERE, "mealie-3.33-backup.zip")
    with (
        zipfile.ZipFile(io.BytesIO(original)) as source,
        zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as out,
    ):
        for entry in source.infolist():
            if not entry.filename.startswith(LEAVE_OUT):
                out.writestr(entry.filename, source.read(entry))
    print("wrote", target)  # noqa: T201


if __name__ == "__main__":
    fill()
    backup()
