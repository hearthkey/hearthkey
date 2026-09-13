/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Patterns_None_NoteInputs */

const en_identities_patterns_none_note = /** @type {(inputs: Identities_Patterns_None_NoteInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`With no patterns the identity can sign in but read nothing. Patterns can be changed later.`)
};

const en_xa2_identities_patterns_none_note = /** @type {(inputs: Identities_Patterns_None_NoteInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ŵìťĥ ñò þàťťèŕñš ťĥè ìðèñťìťý çàñ šìĝñ ìñ ƀùť ŕèàð ñòťĥìñĝ. Þàťťèŕñš çàñ ƀè çĥàñĝèð łàťèŕ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "With no patterns the identity can sign in but read nothing. Patterns can be changed later." |
*
* @param {Identities_Patterns_None_NoteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_patterns_none_note = /** @type {((inputs?: Identities_Patterns_None_NoteInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Patterns_None_NoteInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_patterns_none_note(inputs)
	return en_identities_patterns_none_note(inputs)
});