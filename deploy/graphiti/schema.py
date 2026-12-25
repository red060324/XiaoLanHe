"""Game-domain entity types and bilingual extraction instructions for Graphiti."""

from typing import Dict, Type

ENTITY_TYPE_NAMES = (
    "Game",
    "Character",
    "Skill",
    "Item",
    "Mechanic",
    "Quest",
    "Patch",
)

CUSTOM_EXTRACTION_INSTRUCTIONS = (
    "这是中文游戏攻略与补丁知识库。"
    "请以规范中文名为主名；若原文包含官方英文名，请保留为中文主名加括号英文原名格式（例如 催化剂(Catalyst)、周密计划(Well-Laid Plans)）。"
    "严禁遗漏具体招式、卡牌、法宝、义体、遗物、装备、Boss 与机制之间的克制、互斥、协同与数值变更关系。"
    "如文本为平衡性补丁，请明确抽取变更前与变更后的机制关系。"
)


def build_pydantic_entity_types() -> Dict[str, Type]:
    """Build Pydantic entity-type models lazily when pydantic is installed."""
    from pydantic import BaseModel, Field

    class Game(BaseModel):
        """A video game title or expansion."""

        genre: str = Field(default="", description="Game genre if stated")

    class Character(BaseModel):
        """A playable class, legend, hero, NPC, or boss."""

        role: str = Field(default="", description="Class role or boss archetype")

    class Skill(BaseModel):
        """A card, spell, stance, ability, perk, or tactical/ultimate skill."""

        category: str = Field(default="", description="Skill/card/spell category")

    class Item(BaseModel):
        """A relic, vessel, weapon, charm, cyberware, or consumable item."""

        slot: str = Field(default="", description="Equipment slot or rarity")

    class Mechanic(BaseModel):
        """A gameplay system, status effect, build archetype, or combat rule."""

        scope: str = Field(default="", description="Combat, progression, or ranked rule")

    class Quest(BaseModel):
        """A hidden area, chapter, side quest, or boss encounter."""

        chapter: str = Field(default="", description="Chapter or region")

    class Patch(BaseModel):
        """A balance patch, hotfix, or season update."""

        version: str = Field(default="", description="Patch or season version")

    return {
        "Game": Game,
        "Character": Character,
        "Skill": Skill,
        "Item": Item,
        "Mechanic": Mechanic,
        "Quest": Quest,
        "Patch": Patch,
    }
