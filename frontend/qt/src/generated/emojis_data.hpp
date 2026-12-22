#pragma once
#include <string_view>
#include <array>

namespace sucuri::gen {

struct EmojiCategoryInfo { std::string_view id; std::string_view label; std::string_view icon; };

inline constexpr std::array<std::string_view, 32> kSuggestedEmojis = {{
    "😀",
    "😄",
    "😊",
    "🥰",
    "😎",
    "🤩",
    "🥳",
    "😴",
    "🏖️",
    "✈️",
    "🌴",
    "🚗",
    "🚲",
    "⛺",
    "❤️",
    "⭐",
    "🔥",
    "💯",
    "✅",
    "❗",
    "🎵",
    "🎬",
    "📚",
    "💼",
    "🎮",
    "⚽",
    "📷",
    "🐱",
    "🐶",
    "🌸",
    "🍎",
    "💰",
}};

inline constexpr std::array<std::string_view, 12> kSuggestedEmblems = {{
    "emblem-favorite",
    "emblem-important",
    "emblem-photos",
    "emblem-people",
    "emblem-music",
    "emblem-video",
    "emblem-documents",
    "emblem-downloads",
    "emblem-mail",
    "emblem-new",
    "emblem-default",
    "emblem-web",
}};

inline constexpr std::array<EmojiCategoryInfo, 9> kEmojiCategories = {{
    {"smileys", "Smileys & Emotion", "😀"},
    {"people", "People & Body", "🧑"},
    {"animals", "Animals & Nature", "🐈"},
    {"food", "Food & Drink", "🍎"},
    {"travel", "Travel & Places", "🚗"},
    {"activities", "Activities", "⚽"},
    {"objects", "Objects", "💡"},
    {"symbols", "Symbols", "❤️"},
    {"flags", "Flags", "🚩"},
}};

} // namespace sucuri::gen
