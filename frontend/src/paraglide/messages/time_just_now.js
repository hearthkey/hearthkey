/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Time_Just_NowInputs */

const en_time_just_now = /** @type {(inputs: Time_Just_NowInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`just now`)
};

const en_xa2_time_just_now = /** @type {(inputs: Time_Just_NowInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ĵùšť ñòŵ ъеz]`)
};

/**
* | output |
* | --- |
* | "just now" |
*
* @param {Time_Just_NowInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const time_just_now = /** @type {((inputs?: Time_Just_NowInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Time_Just_NowInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_time_just_now(inputs)
	return en_time_just_now(inputs)
});